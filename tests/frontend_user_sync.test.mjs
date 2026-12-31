import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/userSync';");

test('user sync results', async t => {
  const previousFetch = globalThis.fetch;
  const previousWindow = globalThis.window;
  globalThis.window = { location: { origin: 'http://mum.test' } };
  t.after(() => { globalThis.fetch = previousFetch; globalThis.window = previousWindow; });

  await t.test('a sync that found nothing to change says so', async () => {
    const m = await load();
    assert.equal(m.userSyncChanges({ added: 0, updated: 0, removed: 0 }), 'no changes needed');
  });

  await t.test('requests read the results inside the data envelope', async () => {
    const m = await load();
    const calls = [];
    globalThis.fetch = async request => {
      const path = new URL(request.url).pathname;
      calls.push([request.method, path]);
      return Response.json({ data: { server_id: 4, scope: 'users', added: 0, updated: 1, removed: 0, users: 3 } });
    };
    const counts = await m.syncServerUsers(4);
    assert.equal(m.userSyncChanges(counts), '0 added, 1 updated, 0 removed');
    assert.deepEqual(calls, [['POST', '/api/servers/4/sync-users']]);
  });
});
