import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/playHistory';export {setAccessToken} from './src/store/authStore';");
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

const run = {id: 7, source: 'server', state: 'completed', started_at: '2026-12-18T10:00:00Z', finished_at: '2026-12-18T10:02:05Z', started_by: {uuid: 'u1', name: 'Admin'},
  total: 1500, read: 1500, added: 1234, updated: 0, already_stored: 200, already_recorded: 66, unknown_accounts: 3, accounts: 12, media: {movie: 1000, episode: 234},
  oldest_play: '2024-01-02T00:00:00Z', newest_play: '2026-12-17T00:00:00Z', error_code: null};

function serve(t, body) {
  const old = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = old.fetch; globalThis.window = old.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const asked = [];
  globalThis.fetch = async request => { asked.push(new URL(request.url).pathname); return Response.json(body); };
  return asked;
}

test('the import history list is read and checked', async t => {
  const m = await load();
  m.setAccessToken('session');
  const asked = serve(t, {data: {server_id: 2, imports: [run]}});
  const [read] = await m.readHistoryImports(2);
  assert.deepEqual(asked, ['/api/servers/2/play-history/imports']);
  assert.equal(read.added, 1234);
  assert.equal(read.alreadyRecorded, 66);
  assert.deepEqual(read.startedBy, {uuid: 'u1', name: 'Admin'});
  assert.deepEqual(read.media, {movie: 1000, episode: 234});
  serve(t, {data: {server_id: 2, imports: [{...run, added: -1}]}});
  await assert.rejects(m.readHistoryImports(2));
  serve(t, {data: {server_id: 3, imports: [run]}});
  await assert.rejects(m.readHistoryImports(2));
  serve(t, {data: {server_id: 2, imports: [{...run, media: {movie: 'x'}}]}});
  await assert.rejects(m.readHistoryImports(2));
  await assert.rejects(m.readHistoryImports(0));
});

test('each run says how many days ago it was', async () => {
  const {importDaysAgo} = await load();
  const now = new Date('2026-12-21T09:00:00Z');
  assert.equal(importDaysAgo('2026-12-21T08:00:00Z', now), 'Today');
  assert.equal(importDaysAgo('2026-12-20T08:00:00Z', now), '1 day ago');
  assert.equal(importDaysAgo('2026-12-18T10:00:00Z', now), '3 days ago');
  assert.equal(importDaysAgo('not a time', now), '');
});

test('a run is summed up in a line, and its details in plain words', async () => {
  const {readHistoryImports, importRunTitle, importRunMedia, importRunDuration} = await load();
  void readHistoryImports;
  const parsed = {...run, startedAt: run.started_at, finishedAt: run.finished_at, startedBy: run.started_by, alreadyStored: 200, alreadyRecorded: 66, unknownAccounts: 3,
    oldestPlay: run.oldest_play, newestPlay: run.newest_play, errorCode: null};
  assert.equal(importRunTitle(parsed, 'plex'), 'Added 1,234 plays');
  assert.equal(importRunTitle({...parsed, added: 1}, 'plex'), 'Added 1 play');
  assert.equal(importRunTitle({...parsed, added: 0}, 'plex'), 'Nothing new to add');
  assert.equal(importRunTitle({...parsed, updated: 6400}, 'plex'), 'Added 1,234 plays and details to 6,400');
  assert.equal(importRunTitle({...parsed, added: 0, updated: 1}, 'plex'), 'Added details to 1 play');
  assert.equal(importRunTitle({...parsed, state: 'failed', errorCode: 'file_unreadable'}, 'plex'), 'Stopped: Tautulli’s history could not be read');
  assert.equal(importRunTitle({...parsed, state: 'running'}, 'plex'), 'Importing');
  assert.equal(importRunTitle({...parsed, state: 'failed', errorCode: 'server_read_failed'}, 'plex'), 'Stopped: Plex could not be read');
  assert.equal(importRunTitle({...parsed, state: 'stopped', errorCode: 'interrupted'}, 'jellyfin'), 'Interrupted when MUM stopped');
  assert.equal(importRunMedia({movie: 1000, episode: 234, track: 1, other: 2}), '1,000 movies · 234 episodes · 1 track · 2 other');
  assert.equal(importRunMedia({}), '');
  assert.equal(importRunDuration(parsed), '2m 5s');
  assert.equal(importRunDuration({...parsed, finishedAt: null}), '');
});

// One Import button on the server card opens the dialog; the other places
// that started an import no longer do.
test('importing starts only from the server card\'s dialog', () => {
  const card = source('components/mediaServices/MediaServiceServers.tsx');
  assert.match(card, /importsHistory\(service\.id\)/);
  assert.match(card, /<HistoryImportDialog /);
  assert.match(card, /<FontAwesomeIcon icon=\{faFileImport\} \/>Import History\n/);
  const dialog = source('components/mediaServices/HistoryImportDialog.tsx');
  assert.match(dialog, /aria-label="Import sections"/);
  assert.match(dialog, /Import from \$\{name\}/);
  assert.match(dialog, /'Import history'/);
  assert.match(dialog, /service === 'plex'/);
  assert.match(dialog, /Tautulli/);
  for (const path of ['components/history/HistoryTable.tsx', 'components/servers/ServerUsersCard.tsx', 'pages/ServerDetailPage.tsx', 'components/users/PurgeUsersModal.tsx']) {
    const text = source(path);
    assert.doesNotMatch(text, /startPlayHistoryImport|startPersonHistoryImport/, path);
    assert.doesNotMatch(text, /Import (play )?history<|'Import history'|"Import history"/, path);
  }
});
