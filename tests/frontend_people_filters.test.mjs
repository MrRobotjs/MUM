import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The People page's Filters button counts the filters that are on; sort, page size and search are not filters.
test('People filters', async t => {
  const m = await loadFrontend("export * from './src/lib/peopleFilters';");
  const none = {accountType: 'all', signedIn: 'all', role: '', badge: '', serverId: 'all', discord: 'all'};

  await t.test('nothing picked counts nothing', () => {
    assert.equal(m.countPeopleFilters(none), 0);
    assert.equal(m.peopleFiltersLabel(0), 'Filters');
  });

  await t.test('each picked filter counts once', () => {
    assert.equal(m.countPeopleFilters({...none, serverId: '3', role: 'r1'}), 2);
    assert.equal(m.countPeopleFilters({accountType: 'server', signedIn: 'false', role: 'r1', badge: 'plex:owner', serverId: '3', discord: 'linked'}), 6);
    assert.equal(m.peopleFiltersLabel(1), '1 Active Filter');
    assert.equal(m.peopleFiltersLabel(3), '3 Active Filters');
  });

  await t.test('the choices are the ones the server knows, with everyone first', () => {
    const values = choices => choices.map(choice => choice.value);
    assert.deepEqual(values(m.accountTypeChoices), ['all', 'username', 'server']);
    assert.deepEqual(values(m.signedInChoices), ['all', 'true', 'false']);
    assert.deepEqual(values(m.discordChoices), ['all', 'linked', 'not_linked']);
  });
});

test('the People table offers only the columns someone may see, and names sign-ins and plays', async () => {
  const m = await loadFrontend("export * from './src/lib/peopleColumns';");
  const ids = (...held) => m.peopleColumns(permission => held.includes(permission)).map(column => column.id);
  assert.deepEqual(ids(), ['servers', 'roles', 'signIn', 'lastStreamed', 'added']);
  assert.deepEqual(ids('view_history').slice(5), ['totalPlays', 'watchTime']);
  assert.deepEqual(ids('see_ip_addresses').slice(5), ['lastKnownIp']);
  assert.equal(m.signInWith('june', ['Plex']), 'MUM username');
  assert.equal(m.signInWith('', ['Plex', 'Kavita', 'Plex']), 'Plex, Kavita');
  assert.equal(m.signInWith(undefined, []), 'No sign-in');
  assert.equal(m.playName({title: 'Pilot', parent_title: 'A Show'}), 'A Show · Pilot');
  assert.equal(m.playName({title: 'A Film', parent_title: null}), 'A Film');
});
