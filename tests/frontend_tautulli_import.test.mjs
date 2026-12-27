import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/tautulliImport';export {setAccessToken} from './src/store/authStore';");
const summary = {plays: 18240, people: 23, unknown_people: 2, oldest_play: '2019-03-01T12:00:00Z', newest_play: '2026-12-27T12:00:00Z', new_plays: 8740, updated_plays: 6400, already_stored: 0, already_recorded: 3100, skipped: 1, other_servers: false};
const check = (extra = {}) => ({server_id: 2, state: 'ready', source: 'connection', error_code: null, progress: null, summary, ...extra});
const utc = {mode: 'utc', time_format: '24', time_zone: null}, tokyo = {mode: 'named', time_format: '24', time_zone: 'Asia/Tokyo'};

function serve(t, answer) {
  const old = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = old.fetch; globalThis.window = old.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const asked = [];
  globalThis.fetch = async request => {
    asked.push({line: `${request.method} ${new URL(request.url).pathname}`, type: request.headers.get('content-type'), body: await request.text()});
    return Response.json({data: typeof answer === 'function' ? answer() : answer});
  };
  return asked;
}

test('a check is read and unexpected answers are refused', async t => {
  const m = await load(); m.setAccessToken('session');
  let answer = check();
  const asked = serve(t, () => answer);
  const got = await m.readTautulliCheck(2);
  assert.equal(got.summary.newPlays, 8740);
  assert.equal(got.summary.unknownPeople, 2);
  assert.equal(asked[0].line, 'GET /api/servers/2/play-history/tautulli');
  answer = {server_id: 2, state: 'failed', source: 'file', error_code: 'not_tautulli', progress: null, summary: null};
  assert.equal((await m.readTautulliCheck(2)).errorCode, 'not_tautulli');
  for (const bad of [check({server_id: 3}), check({state: 'done'}), check({summary: null}), check({state: 'reading'}), check({summary: {...summary, plays: -1}}), check({summary: {...summary, oldest_play: 'x'}})]) {
    answer = bad;
    await assert.rejects(m.readTautulliCheck(2));
  }
  await assert.rejects(m.readTautulliCheck(0));
});

test('the connection and the file are each sent once', async t => {
  const m = await load(); m.setAccessToken('session');
  const asked = serve(t, {server_id: 2, state: 'reading', source: 'connection', error_code: null, progress: {step: 'waiting', done: 0, total: null, seconds: 0}, summary: null});
  await m.connectTautulli(2, 'http://tautulli.test:8181', 'key');
  assert.deepEqual(asked.splice(0), [{line: 'POST /api/servers/2/play-history/tautulli/connect', type: 'application/json', body: '{"address":"http://tautulli.test:8181","api_key":"key"}'}]);
  await m.checkTautulliFile(2, new Blob(['SQLite']));
  assert.deepEqual(asked.splice(0).map(a => [a.line, a.type, a.body]), [['GET /api/servers/2/play-history/tautulli', null, ''], ['POST /api/servers/2/play-history/tautulli/file', 'application/octet-stream', 'SQLite']]);
  await m.discardTautulliCheck(2);
  assert.equal(asked[0].line, 'DELETE /api/servers/2/play-history/tautulli');
  await assert.rejects(m.importTautulliPlays(2)); // not told that it runs
});

test('what importing would do is said in plain words', async t => {
  const m = await load(); m.setAccessToken('session');
  let answer = check();
  serve(t, () => answer);
  const found = (await m.readTautulliCheck(2)).summary;
  assert.match(m.tautulliFound(found, utc), /^18,240 plays by 23 people, .*2019.* – .*2026/);
  assert.deepEqual(m.tautulliOutcome(found, 'Home'), [
    '8,740 plays will be added.',
    '6,400 plays came from Home’s own history and will gain details.',
    '3,100 plays were already recorded by MUM and will be skipped.',
    '21 people have an account in MUM, 2 don’t. Their plays are kept and show up if the account is added.',
    '1 entry has impossible times and will be left out.',
  ]);
  answer = check({summary: {...summary, plays: 0, people: 0, unknown_people: 0, oldest_play: null, newest_play: null, new_plays: 0, updated_plays: 0, already_recorded: 0, skipped: 0}});
  const none = (await m.readTautulliCheck(2)).summary;
  assert.equal(m.tautulliFound(none, utc), 'No plays found');
  assert.deepEqual(m.tautulliOutcome(none, 'Home'), []);
  assert.match(m.tautulliFailure('other_server', 'Home'), /different Plex server, not Home/);
  assert.equal(m.tautulliFailure('something_new', 'Home'), 'The history couldn’t be checked.');
});

test('a running check says what it is doing and how far it is', async t => {
  const m = await load(); m.setAccessToken('session');
  let progress = {step: 'receiving', done: 25_000_000, total: 78_600_000, seconds: 45};
  serve(t, () => check({state: 'reading', summary: null, progress}));
  const read = (await m.readTautulliCheck(2)).progress;
  assert.deepEqual(m.tautulliStep(read, 'connection'), {title: 'Downloading Tautulli’s history', detail: '25.0 MB of 78.6 MB', percent: 31});
  assert.deepEqual(m.tautulliStep({...read, step: 'waiting', done: 0, total: null}, 'connection'), {title: 'Waiting for Tautulli to copy its history', detail: '', percent: null});
  assert.deepEqual(m.tautulliStep({...read, step: 'reading', done: 3850, total: 7700}, 'file'), {title: 'Comparing the plays with what MUM has', detail: '3,850 of 7,700 plays', percent: 50});
  assert.equal(m.elapsed(45), '0:45');
  assert.equal(m.elapsed(723), '12:03');
  for (const bad of [null, {...progress, step: 'thinking'}, {...progress, done: 9e9}, {...progress, seconds: -1}]) {
    progress = bad;
    await assert.rejects(m.readTautulliCheck(2));
  }
});

// Every reason the server can give has its own explanation.
test('each failed check explains itself', async () => {
  const m = await load();
  const go = readFileSync(new URL('../server/tautulli_import.go', import.meta.url), 'utf8');
  const codes = [...go.slice(go.indexOf('func tautulliErrorCode'), go.indexOf('return "check_failed"')).matchAll(/, "([a-z_]+)"\}/g)].map(found => found[1]);
  assert.ok(codes.length >= 10, codes.join());
  for (const code of codes) assert.notEqual(m.tautulliFailure(code, 'Home'), 'The history couldn’t be checked.', code);
});
