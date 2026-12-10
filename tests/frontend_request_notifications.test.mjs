import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requestNotifications';export {setAccessToken} from './src/store/authStore';");

test('Request notification setting', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('reads and saves one switch', async () => {
    const sent = [];
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, r.method === 'PUT' ? await r.json() : null]); return Response.json({data: {enabled: r.method !== 'PUT'}}); };
    assert.equal(await a.fetchRequestNotifications(a.REQUEST_NOTIFICATIONS_PATH), true);
    assert.equal(await a.saveRequestNotifications(false), false);
    assert.deepEqual(sent, [['GET', '/api/account/request-notifications', null], ['PUT', '/api/account/request-notifications', {enabled: false}]]);
  });

  await t.test('anything but a boolean is refused', async () => {
    for (const data of [{}, {enabled: 'yes'}, null]) {
      globalThis.fetch = async () => Response.json({data});
      await assert.rejects(a.fetchRequestNotifications(a.REQUEST_NOTIFICATIONS_PATH));
    }
  });
});
