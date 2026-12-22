import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/editFeatures';export {editOutcomeMessage} from './src/lib/editOperations';");
const capabilities = {
  plex: ['users.downloads.update', 'users.live_tv.update', 'users.plex_home.update'],
  jellyfin: ['users.downloads.update', 'users.live_tv.update'],
  kavita: ['users.downloads.update'],
  komga: [],
};
const detail = (uuid, server, type, values = {}) => ({uuid, user_type: 'service', display_name: uuid, server_id: server, server_nickname: `${type}-${server}`, service_type: type, allow_downloads: null, allow_live_tv: null, plex_home: null, allow_4k_transcode: null, ...values});

test('each server shows only the settings its service can change', async () => {
  const m = await load();
  const accounts = [
    detail('p', 1, 'plex', {allow_downloads: true, allow_live_tv: false, plex_home: false, allow_4k_transcode: true}),
    detail('j', 2, 'jellyfin', {allow_downloads: true, allow_live_tv: true, allow_4k_transcode: true}),
    detail('k', 3, 'kavita', {allow_downloads: false}),
    detail('c', 4, 'komga'),
    {uuid: 'mum', user_type: 'local', display_name: 'Someone'},
  ].map(m.readFeatureAccount).filter(Boolean);
  assert.equal(accounts.length, 4, 'MUM accounts have no server features');
  const servers = m.featureServers(accounts, capabilities);
  assert.deepEqual(servers.map(s => [s.serverName, s.settings]), [
    ['jellyfin-2', ['allow_downloads', 'allow_live_tv', 'allow_4k_transcode']],
    ['kavita-3', ['allow_downloads']],
    ['plex-1', ['allow_downloads', 'allow_live_tv', 'plex_home', 'allow_4k_transcode']],
  ]);
  assert.equal(servers[2].current.plex_home, false);
});

test('accounts that differ show Mixed, and unreported values show Unknown', async () => {
  const m = await load();
  const accounts = [detail('a', 2, 'jellyfin', {allow_downloads: true, allow_live_tv: null}), detail('b', 2, 'jellyfin', {allow_downloads: false, allow_live_tv: null})].map(m.readFeatureAccount);
  const [server] = m.featureServers(accounts, capabilities);
  assert.equal(server.current.allow_downloads, 'mixed');
  assert.equal(server.current.allow_live_tv, 'unknown');
  assert.equal(server.current.allow_4k_transcode, 'unknown');
});

test('a Mixed switch left alone changes nobody, and flipping it sets every account on that server', async () => {
  const m = await load();
  const accounts = [
    detail('a', 2, 'jellyfin', {allow_downloads: true, allow_live_tv: true, allow_4k_transcode: true}),
    detail('b', 2, 'jellyfin', {allow_downloads: false, allow_live_tv: true, allow_4k_transcode: true}),
    detail('p', 1, 'plex', {allow_downloads: false, allow_live_tv: false, plex_home: true, allow_4k_transcode: true}),
  ].map(m.readFeatureAccount);
  const [jellyfin, plex] = m.featureServers(accounts, capabilities);
  assert.deepEqual(m.featureRequests([jellyfin, plex], {}), []);
  let choices = m.chooseFeature({}, jellyfin, 'allow_downloads', true);
  choices = m.chooseFeature(choices, jellyfin, 'allow_4k_transcode', false);
  choices = m.chooseFeature(choices, plex, 'plex_home', false);
  choices = m.chooseFeature(choices, plex, 'allow_live_tv', true);
  // Switching a known value back to what it was is no change.
  assert.deepEqual(m.chooseFeature(m.chooseFeature({}, plex, 'allow_live_tv', true), plex, 'allow_live_tv', false), {});
  const requests = m.featureRequests([jellyfin, plex], choices);
  assert.deepEqual(requests.map(r => [r.label, r.ids, r.intent]), [
    ['Features · jellyfin-2', ['a', 'b'], {action: 'update_features', allow_downloads: true}],
    ['4K transcoding · jellyfin-2', ['a', 'b'], {action: 'set_4k_transcode', allow_4k_transcode: false}],
    ['Features · plex-1', ['p'], {action: 'update_features', allow_live_tv: true}],
    ['Plex Home · plex-1', ['p'], {action: 'set_plex_home', plex_home: false}],
  ]);
  assert.equal(m.featureChanged(choices, jellyfin), true);
  assert.equal(m.featureChanged({}, jellyfin), false);
});

test('reviewed feature edits read as plain sentences', async () => {
  const m = await load();
  assert.equal(m.describeFeatureIntent({action: 'update_features', allow_downloads: true, allow_live_tv: false}), 'Allow downloads. Turn Live TV off.');
  assert.equal(m.describeFeatureIntent({action: 'update_features', allow_downloads: false}), 'Block downloads.');
  assert.match(m.describeFeatureIntent({action: 'set_plex_home', plex_home: true}), /Plex Home invitation/);
  assert.match(m.describeFeatureIntent({action: 'set_plex_home', plex_home: false}), /Take them out of Plex Home/);
  assert.equal(m.describeFeatureIntent({action: 'set_4k_transcode', allow_4k_transcode: false}), 'Block 4K transcoding.');
  assert.equal(m.describeFeatureIntent({action: 'delete_users'}), null);
});

test('skipped feature edits explain why', async () => {
  const m = await load();
  const receipt = reason => ({id: 'x', revision: '1', state: 'completed', action: 'update_features', warnings: [], effects: [], results: [{uuid: 'a', outcome: 'skipped', reason}], summary: {updated: 0, deleted: 0, unchanged: 0, skipped: 1, failed: 0, unknown: 0, pending: 0}});
  assert.match(m.editOutcomeMessage([receipt('setting_unsupported')]), /server cannot change that setting/);
  assert.match(m.editOutcomeMessage([receipt('setting_unknown')]), /did not report/);
  assert.match(m.editOutcomeMessage([receipt('plex_managed_user')]), /managed Plex user/);
  assert.match(m.editOutcomeMessage([receipt('plex_home_invite_pending')]), /invitation is still waiting/);
});
