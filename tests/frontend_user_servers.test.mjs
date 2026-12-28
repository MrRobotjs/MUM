import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The Users screens read the servers' names and libraries without their
// addresses, so people who are not administrators can use them.
const server = (extra = {}) => ({id: 1, server_nickname: 'Plex++', service_type: 'plex', color: '#e5a00d', effective_active: true, capabilities: ['users.libraries.update'], ...extra});

test('servers and libraries for the Users screens', async t => {
  const old = {window: globalThis.window, fetch: globalThis.fetch};
  t.after(() => Object.assign(globalThis, old));
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const m = await loadFrontend("export * from './src/lib/userServers';export {setAccessToken} from './src/store/authStore';");
  m.setAccessToken('session');
  const paths = [];
  const answer = data => { globalThis.fetch = async request => { paths.push(new URL(request.url).pathname); return Response.json({data}); }; };

  await t.test('servers are checked before use', async () => {
    answer([server()]);
    assert.deepEqual(await m.fetchUserServers(), [server()]);
    for (const bad of [{}, [server({id: '1'})], [server({capabilities: null})], [server({effective_active: 1})]]) {
      answer(bad);
      await assert.rejects(m.fetchUserServers(), /Unexpected servers/);
    }
  });

  await t.test('libraries come from the chosen server and are checked', async () => {
    paths.length = 0;
    const library = {id: 11, external_id: 'movie', name: 'Movies', library_type: 'movie'};
    answer([library]);
    assert.deepEqual(await m.fetchUserServerLibraries(3), [library]);
    assert.deepEqual(paths, ['/api/users/servers/3/libraries']);
    answer([{...library, id: '11'}]);
    await assert.rejects(m.fetchUserServerLibraries(3), /Unexpected libraries/);
  });

  await t.test('what can be changed is known per media service, from servers that are on', () => {
    assert.deepEqual(m.accountCapabilities([server(), server({id: 2, service_type: 'Jellyfin', capabilities: ['users.downloads.update']}), server({id: 3, service_type: 'kavita', effective_active: false, capabilities: []})]),
      {plex: ['users.libraries.update'], jellyfin: ['users.downloads.update']});
  });
});
