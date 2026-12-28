import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/seerrImport';export {setAccessToken} from './src/store/authStore';");
const summary = {people: 13, left_out: 0, oldest_request: '2023-03-04T12:00:00Z', newest_request: '2026-12-26T12:00:00Z',
  skipped_people: [{name: 'Jun', reason: 'plex', requests: 9, issues: 1}, {name: 'Kitchen TV', reason: 'seerr_only', requests: 3, issues: 0}],
  requests: {found: 214, new: 187, already: 15, unlisted: 0, available: 151, approved: 14, pending: 6, declined: 14, failed: 2},
  issues: {found: 9, new: 8, already: 0, unlisted: 0, open: 3, fixed: 5}, blocked_titles: {found: 4, new: 3, already: 1, unlisted: 0}};
const last = {state: 'completed', finished_at: '2026-12-27T16:12:00Z', requests: 187, issues: 8, blocked_titles: 3, people_skipped: 2};
const status = (extra = {}) => ({state: 'ready', error_code: null, progress: null, summary, last_import: null, ...extra});
const running = {step: 'requests', done: 132, total: 214, seconds: 4};
const utc = {mode: 'utc', time_format: '12', time_zone: null};
const plain = text => text.replace(/\u202f/g, ' ');

test('the import is read and unexpected answers are refused', async () => {
  const m = await load();
  const got = m.parseSeerrImport(status({last_import: last}));
  assert.equal(got.summary.requests.new, 187);
  assert.equal(got.lastImport.peopleSkipped, 2);
  assert.equal(m.parseSeerrImport(status({state: 'importing', summary: null, progress: {...running, step: 'importing'}})).progress.done, 132);
  for (const bad of [null, status({state: 'done'}), status({summary: null}), status({state: 'reading', summary: null}), status({progress: running}), status({state: 'none'}),
    status({summary: {...summary, people: -1}}), status({summary: {...summary, requests: {...summary.requests, new: '1'}}}), status({summary: {...summary, skipped_people: [{name: 'A', reason: 'x', requests: 0, issues: 0}]}}),
    status({state: 'reading', summary: null, progress: {...running, done: 300}}), status({last_import: {...last, finished_at: 'x'}})]) assert.throws(() => m.parseSeerrImport(bad));
});

test('the key goes to MUM once and only what is chosen is imported', async t => {
  const m = await load(); m.setAccessToken('session');
  const old = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = old.fetch; globalThis.window = old.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const asked = [];
  globalThis.fetch = async request => {
    asked.push([`${request.method} ${new URL(request.url).pathname}`, await request.text()]);
    return Response.json({data: status()});
  };
  await m.checkSeerr('http://seerr.test:5055', 'key');
  await m.startSeerrImport({requests: true, issues: false, blockedTitles: true});
  await m.discardSeerrCheck();
  assert.deepEqual(asked, [
    ['POST /api/admin-requests/seerr-import/check', '{"address":"http://seerr.test:5055","api_key":"key"}'],
    ['POST /api/admin-requests/seerr-import/start', '{"requests":true,"issues":false,"blocked_titles":true}'],
    ['DELETE /api/admin-requests/seerr-import', ''],
  ]);
});

test('what was found is said in plain words', async () => {
  const m = await load();
  const s = m.parseSeerrImport(status()).summary;
  assert.match(m.seerrFound(s, utc), /^Found 214 requests, 9 issues and 4 blocked titles in Seerr, from .*2023 to .*2026\.$/);
  assert.deepEqual(m.seerrKinds(s).map(k => [k.key, k.new, k.detail]), [
    ['requests', 187, '151 available, 14 approved, 6 pending, 14 declined, 2 failed. 15 more are already in MUM.'],
    ['issues', 8, '3 open, 5 fixed, with their comments.'],
    ['blockedTitles', 3, '1 more is already blocked in MUM.'],
  ]);
  assert.equal(m.seerrMatched(s), '11 of 13 people matched');
  assert.deepEqual(s.skippedPeople.map(p => [m.skippedReason(p), m.skippedCounts(p)]), [['Plex account without a MUM account', '9 requests, 1 issue'], ['Only has a Seerr login', '3 requests']]);
  assert.equal(m.nobodyMatches(s), false);
  const nobody = {...s, people: 2};
  assert.equal(m.nobodyMatches(nobody), true);
  assert.match(m.nobodyMatchesText(nobody), /^None of the 2 people in this Seerr have a linked account/);
  const none = m.parseSeerrImport(status({summary: {...summary, issues: {found: 1, new: 0, already: 0, unlisted: 1, open: 0, fixed: 0}}})).summary;
  assert.equal(m.seerrKinds(none)[1].detail, '1 is left out because TMDB no longer lists the title.');
});

test('progress, failures and the last import are said in plain words', async () => {
  const m = await load();
  assert.deepEqual(m.seerrStep(running), {title: 'Reading requests', detail: '132 of 214', percent: 61});
  assert.deepEqual(m.seerrStep({...running, step: 'connecting', done: 0, total: null}), {title: 'Connecting to Seerr', detail: '', percent: null});
  assert.match(m.seerrFailure('key_refused'), /didn’t accept the API key/);
  assert.equal(m.seerrFailure('new_code'), 'Seerr couldn’t be checked.');
  const read = extra => m.parseSeerrImport(status({last_import: {...last, ...extra}})).lastImport;
  const say = (extra, now = '2026-12-27T18:00:00Z') => plain(m.lastImportText(read(extra), utc, now));
  assert.equal(say({}), 'Last import today at 4:12 PM: 187 requests, 8 issues and 3 blocked titles. 2 people were skipped.');
  assert.match(say({people_skipped: 1}, '2026-12-28T01:00:00Z'), /^Last import yesterday at 4:12 PM: .* 1 person was skipped\.$/);
  assert.equal(say({requests: 0, issues: 0, blocked_titles: 0, people_skipped: 0}), 'Last import today at 4:12 PM: nothing new.');
  assert.match(say({state: 'stopped', people_skipped: 0}), /stopped early.*Import again to add the rest\.$/);
});
