import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The owner is asked whether each server's owner account (or the account MUM's
// key belongs to, or an administrator) is theirs. Nothing links on its own.
async function load() {
  return loadFrontend("export * from './src/lib/yourAccounts';export {setAccessToken} from './src/store/authStore';");
}

const account = (extra = {}) => ({
  service_uuid: '11111111-1111-4111-8111-111111111111', server_id: 2, server_nickname: 'Plex++', service_type: 'plex',
  username: 'AllCinema', email: 'a@example.com', standing: 'owner', holder_uuid: '22222222-2222-4222-8222-222222222222',
  holder_name: 'allcinema', verified: true, dismissed: false, ...extra,
});

test('your accounts adapter', async t => {
  const before = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = before.fetch; globalThis.window = before.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};

  await t.test('reads the accounts', async () => {
    const m = await load(); m.setAccessToken('session');
    let seen;
    globalThis.fetch = async req => { seen = new URL(req.url).pathname; return Response.json({data: {accounts: [account(), account({service_uuid: '33333333-3333-4333-8333-333333333333', holder_uuid: null, holder_name: '', standing: 'admin', verified: false})]}}); };
    const accounts = await m.readYourAccounts();
    assert.equal(seen, '/api/users/your-accounts');
    assert.deepEqual(accounts[0], {service: account().service_uuid, serverId: 2, server: 'Plex++', serviceType: 'plex', username: 'AllCinema', email: 'a@example.com',
      standing: 'owner', holder: account().holder_uuid, holderName: 'allcinema', verified: true, dismissed: false});
    assert.equal(accounts[1].holder, null);
  });

  await t.test('rejects malformed or repeated accounts', async () => {
    const m = await load(); m.setAccessToken('session');
    for (const accounts of [[account({standing: 'boss'})], [account({holder_uuid: 'x'})], [account({verified: 'yes'})], [account(), account()], null]) {
      globalThis.fetch = async () => Response.json({data: {accounts}});
      await assert.rejects(m.readYourAccounts());
    }
  });

  await t.test('links, dismisses and restores one account', async () => {
    const m = await load(); m.setAccessToken('session');
    const calls = [];
    globalThis.fetch = async req => { calls.push([new URL(req.url).pathname, await req.json()]); return Response.json({data: {}}); };
    const [first] = await (async () => { globalThis.fetch = async () => Response.json({data: {accounts: [account()]}}); return m.readYourAccounts(); })();
    globalThis.fetch = async req => { calls.push([new URL(req.url).pathname, await req.json()]); return Response.json({data: {}}); };
    await m.answerYourAccount(first, 'link');
    await m.answerYourAccount(first, 'dismiss');
    await m.answerYourAccount(first, 'restore');
    const body = {service_uuid: first.service};
    assert.deepEqual(calls, [['/api/users/your-accounts/link', body], ['/api/users/your-accounts/dismiss', body], ['/api/users/your-accounts/restore', body]]);
  });
});
