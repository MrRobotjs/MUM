import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/linkedAccounts';");
const row = (uuid, owner) => ({uuid, displayName: uuid, serviceType: 'jellyfin', serverName: 'Home', avatarUrl: null, owner: owner ? {uuid: owner, name: owner.toUpperCase()} : null});
const names = {a: 'tofa-alt', b: 'plex-alt'};
const name = uuid => names[uuid] ?? uuid;

test('each changed row becomes a link, a move or an unlink, grouped by destination', async () => {
  const m = await load();
  const rows = [row('owned-a', 'a'), row('free'), row('owned-b', 'b'), row('same', 'b'), row('second-a', 'a')];
  const choices = {'owned-a': 'b', free: 'b', 'owned-b': '', same: 'b', 'second-a': 'b'};
  assert.deepEqual(m.linkEditRequests(rows, choices, name), [
    {label: 'Link to plex-alt', ids: ['free'], intent: {action: 'link_local', target_local_user_uuid: 'b'}},
    {label: 'Move to plex-alt', ids: ['owned-a', 'second-a'], intent: {action: 'move_local', target_local_user_uuid: 'b'}},
    {label: 'Unlink accounts', ids: ['owned-b'], intent: {action: 'unlink_local'}},
  ]);
});

test('a row set back to its owner is not a change', async () => {
  const m = await load();
  const rows = [row('owned-a', 'a'), row('free')];
  assert.equal(m.linkChanged(rows, {'owned-a': 'a', free: ''}), false);
  assert.equal(m.linkChanged(rows, {'owned-a': 'b', free: ''}), true);
  assert.deepEqual(m.linkEditRequests(rows, {'owned-a': 'a', free: ''}, name), []);
});

test('the summary spells out each move with its direction', async () => {
  const m = await load();
  const rows = [row('owned-a', 'a'), row('free'), row('owned-b', 'b')];
  assert.equal(m.linkSummary(rows, {'owned-a': 'b', free: 'a', 'owned-b': ''}, name),
    '3 changes: owned-a: tofa-alt → plex-alt; free: nobody → tofa-alt; owned-b: plex-alt → nobody. Nothing changes until you confirm on Review.');
  assert.equal(m.linkSummary(rows, {'owned-a': 'a', free: '', 'owned-b': 'b'}, name), 'No changes yet.');
});
