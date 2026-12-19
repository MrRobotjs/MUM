import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// People removed from every server they were on: the Users page lists them so
// an administrator keeps or deletes each MUM account.
async function load() {
  return loadFrontend("export * from './src/lib/serverAccessReview';export {setAccessToken} from './src/store/authStore';");
}

const person = (extra = {}) => ({uuid: '11111111-1111-4111-8111-111111111111', name: 'alex', servers: ['Plex++'], removed_at: '2026-12-18T10:00:00Z', kept: false, ...extra});

test('server access review adapter', async t => {
  const before = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = before.fetch; globalThis.window = before.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};

  await t.test('reads the people to review', async () => {
    const m = await load(); m.setAccessToken('session');
    let seen;
    globalThis.fetch = async req => { seen = new URL(req.url); return Response.json({data: {people: [person()]}}); };
    const people = await m.readAccessReviews();
    assert.equal(seen.pathname, '/api/users/without-server-access');
    assert.deepEqual(people, [person()]);
  });

  await t.test('rejects malformed or repeated people', async () => {
    const m = await load(); m.setAccessToken('session');
    for (const people of [[person({uuid: 'x'})], [person({servers: 'Plex++'})], [person({removed_at: null})], [person({kept: 1})], [person(), person()], 'none']) {
      globalThis.fetch = async () => Response.json({data: {people}});
      await assert.rejects(m.readAccessReviews());
    }
  });

  await t.test('keeps the chosen people and reports how many', async () => {
    const m = await load(); m.setAccessToken('session');
    let body, method;
    globalThis.fetch = async req => { method = req.method; body = await req.json(); return Response.json({data: {kept: 2}}); };
    assert.equal(await m.keepAccessReviews(['a', 'b']), 2);
    assert.equal(method, 'POST');
    assert.deepEqual(body, {user_uuids: ['a', 'b']});
    await assert.rejects(m.keepAccessReviews([]));
  });

  await t.test('puts kept people back to waiting', async () => {
    const m = await load(); m.setAccessToken('session');
    let body, path;
    globalThis.fetch = async req => { path = new URL(req.url).pathname; body = await req.json(); return Response.json({data: {restored: 1}}); };
    assert.equal(await m.restoreAccessReviews(['a']), 1);
    assert.equal(path, '/api/users/without-server-access/restore');
    assert.deepEqual(body, {user_uuids: ['a']});
    await assert.rejects(m.restoreAccessReviews([]));
  });
});
