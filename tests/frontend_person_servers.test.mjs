import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// One card per person: a MUM account carries its server accounts.
const load = () => loadFrontend("export * from './src/lib/personServers'");
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

const server = (extra = {}) => ({uuid: 'aaaaaaaa-0000-4000-8000-000000000001', server_id: 1, server_nickname: 'Media Box', service_type: 'jellyfin', username: 'hello.w', email: null,
  service_join_date: '2026-10-02T00:00:00Z', access_expires_at: null, last_streamed_at: null, libraries: ['Movies'], has_all_libraries: false, badges: [], avatar_url: null, ...extra});

test('a person\'s servers are checked before use', async () => {
  const {parsePersonServers} = await load();
  assert.deepEqual(parsePersonServers(undefined), []);
  const [parsed] = parsePersonServers([server()]);
  assert.equal(parsed.server_nickname, 'Media Box');
  for (const bad of [{}, [server({server_id: '1'})], [server({libraries: 'Movies'})], [server({badges: [{badge: 'admin'}]})], [server({uuid: 'bad id'})], [server({service_type: 'Plex!'})], [server({avatar_url: 5})]])
    assert.throws(() => parsePersonServers(bad), /Unexpected servers/);
});

test('the card combines dates and libraries across servers', async () => {
  const {personSummary} = await load();
  const summary = personSummary([
    server({service_join_date: '2026-10-02T00:00:00Z', access_expires_at: '2027-03-01T00:00:00Z', libraries: ['Movies', 'TV']}),
    server({uuid: 'aaaaaaaa-0000-4000-8000-000000000002', server_nickname: 'Home Plex', service_join_date: '2026-08-14T00:00:00Z', access_expires_at: '2027-01-15T00:00:00Z', libraries: ['Anime']}),
  ]);
  assert.equal(summary.earliestJoin, '2026-08-14T00:00:00Z');
  assert.deepEqual(summary.soonestExpiry, {at: '2027-01-15T00:00:00Z', server: 'Home Plex'});
  assert.equal(summary.libraryCount, 3);
  assert.deepEqual(personSummary([]), {earliestJoin: null, soonestExpiry: null, libraryCount: 0});
});

test('ticking a person selects them and each of their server accounts', async () => {
  const {expandPersonSelection} = await load();
  const users = [
    {uuid: 'person', user_type: 'local', display_name: 'helloworld', servers: [server(), server({uuid: 'second', server_nickname: 'Home Plex'})]},
    {uuid: 'loner', user_type: 'service', display_name: 'loner', server_nickname: 'Media Box'},
    {uuid: 'other', user_type: 'local', display_name: 'other', servers: []},
  ];
  const {ids, names} = expandPersonSelection(users, new Set(['person', 'loner']));
  assert.deepEqual([...ids].sort(), ['aaaaaaaa-0000-4000-8000-000000000001', 'loner', 'person', 'second']);
  assert.equal(names.person, 'helloworld (MUM account)');
  assert.equal(names.second, 'helloworld · Home Plex');
  assert.equal(names.loner, 'loner · Media Box');
  // An account ticked on another page stays selected.
  assert.ok(expandPersonSelection(users, new Set(['elsewhere'])).ids.has('elsewhere'));
  // The dialog lists a person with their server accounts under them.
  const {groups} = expandPersonSelection(users, new Set(['person', 'loner']));
  assert.deepEqual(groups.map(g => [g.uuid, g.accounts.map(a => a.uuid)]), [['person', ['aaaaaaaa-0000-4000-8000-000000000001', 'second']], ['loner', []]]);
  assert.equal(groups[0].accounts[1].server_nickname, 'Home Plex');
  assert.equal(groups[0].accounts[0].name, 'hello.w');
});

test('the Users page asks for one card per person and the server page does not', () => {
  assert.match(source('hooks/useUsersPaginated.ts'), /if \(filters\.people\) params\.set\('people', 'true'\)/);
  assert.match(source('pages/UsersListPage.tsx'), /people: true/);
  assert.doesNotMatch(source('pages/ServerDetailPage.tsx'), /people: true/);
});
