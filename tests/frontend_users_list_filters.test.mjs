import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The Users page's Filters button counts the filters that are on; sort, page size and search are not filters.
test('Users list filters', async t => {
  const m = await loadFrontend("export * from './src/lib/usersListFilters';");
  const none = {userType: 'all', role: '', badge: '', serverId: 'all', filterType: 'none'};

  await t.test('nothing picked counts nothing', () => {
    assert.equal(m.countUserFilters(none), 0);
    assert.equal(m.userFiltersLabel(0), 'Filters');
  });

  await t.test('each picked filter counts once', () => {
    assert.equal(m.countUserFilters({...none, serverId: '3', role: 'r1'}), 2);
    assert.equal(m.countUserFilters({userType: 'local', role: 'r1', badge: 'plex:owner', serverId: '3', filterType: 'has_discord'}), 5);
    assert.equal(m.userFiltersLabel(1), '1 Active Filter');
    assert.equal(m.userFiltersLabel(3), '3 Active Filters');
  });
});
