import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const m = await loadFrontend("export * from './src/lib/serverRefreshSettings';", {mock: {filter: /util\/apiClient$/, module: () => 'export const requestJson=async()=>({data:null});'}});
const saved = {revision: 3, server_revision: 1, users_interval_hours: 6, libraries_interval_hours: 24, users_on_startup: true, libraries_on_startup: false, include_episodes_and_tracks: false};

test('a job edits only its own part of the server refresh settings', () => {
  assert.deepEqual(m.jobSettings(saved, 'users'), {interval_hours: 6, on_startup: true, include_episodes_and_tracks: false});
  const libraries = m.withJobSettings(saved, 'libraries', {interval_hours: 12, on_startup: true, include_episodes_and_tracks: true});
  assert.deepEqual(libraries, {...saved, libraries_interval_hours: 12, libraries_on_startup: true, include_episodes_and_tracks: true});
  // The users job never changes whether libraries include episodes and tracks.
  const users = m.withJobSettings(libraries, 'users', {interval_hours: 2, on_startup: false, include_episodes_and_tracks: false});
  assert.deepEqual(users, {...libraries, users_interval_hours: 2, users_on_startup: false});
});

test('refresh settings and intervals are checked before use', () => {
  assert.equal(m.validRefreshSettings(saved), true);
  for (const broken of [null, {...saved, users_interval_hours: 0}, {...saved, libraries_interval_hours: 8761}, {...saved, users_on_startup: 'yes'}, {...saved, revision: 0}])
    assert.equal(m.validRefreshSettings(broken), false);
  assert.equal(m.validIntervalHours(1), true);
  assert.equal(m.validIntervalHours(1.5), false);
  assert.equal(m.validIntervalHours(NaN), false);
});
