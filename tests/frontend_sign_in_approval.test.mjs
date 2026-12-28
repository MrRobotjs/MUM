import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

const id = '0b0b0b0b-0000-4000-8000-000000000001', token = 'T'.repeat(43);

const load = async t => {
  // React's server renderer opens a channel that would keep the test running.
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  return loadFrontend(`export * from './src/lib/signInApproval'; export { safeNextPath } from './src/router/routePaths'; export { SignInWithPhone } from './src/components/SignInWithPhone'; export { renderToStaticMarkup } from 'react-dom/server'; export { createElement } from 'react';`);
};

function answering(t) {
  const before = globalThis.fetch, beforeWindow = globalThis.window;
  t.after(() => { globalThis.fetch = before; globalThis.window = beforeWindow; });
  globalThis.window = { location: { origin: 'https://mum.example' }, sessionStorage: { setItem() {} } };
  const state = { calls: [], status: 200, body: {} };
  globalThis.fetch = async (request) => {
    state.calls.push(`${request.method} ${new URL(request.url).pathname} ${request.method === 'GET' ? '' : await request.text()}`.trim());
    return new Response(JSON.stringify(state.body), { status: state.status, headers: { 'Content-Type': 'application/json' } });
  };
  return state;
}

test('the QR code only uses an address a phone can open', async t => {
  const m = await load(t);
  assert.equal(m.phoneAddress('https://mum.example', 'http://192.168.1.20:5699'), 'https://mum.example');
  assert.equal(m.phoneAddress('', 'http://192.168.1.20:5699'), 'http://192.168.1.20:5699');
  assert.equal(m.phoneAddress('https://mum.example', 'http://localhost:5699'), 'https://mum.example');
  for (const own of ['http://localhost:5699', 'http://127.0.0.1:5699', 'http://[::1]:5699']) assert.equal(m.phoneAddress('', own), null, own);
  assert.match(m.phoneAddressNote('http://192.168.1.20:5699'), /same network/);
  assert.match(m.phoneAddressNote('https://mum.example'), /Enter the code instead/);
});

test('the id comes from the address and survives signing in first', async t => {
  const m = await load(t);
  assert.equal(m.idFromHash(`#${id}`), id);
  for (const bad of ['', '#', '#../../logout', `#${id}/stop`]) assert.equal(m.idFromHash(bad), null);
  assert.equal(m.safeNextPath(`${m.APPROVE_PATH}#${id}`), `/approve#${id}`);
});

test('the computer reads every state and trusts nothing else', async t => {
  const m = await load(t), server = answering(t);
  const check = data => { server.body = { data }; return m.checkApproval(); };
  assert.deepEqual(await check({ id, status: 'waiting', number: null, seconds_left: 100 }), { status: 'waiting' });
  assert.deepEqual(await check({ id, status: 'opened', number: 47, seconds_left: 98 }), { status: 'opened', number: 47, secondsLeft: 98 });
  assert.deepEqual(await check({ id, status: 'stopped', number: null }), { status: 'stopped' });
  assert.deepEqual(await check({ id, status: 'expired', number: null }), { status: 'expired' });
  assert.deepEqual(await check({ id, status: 'signed_in', access_token: token }), { status: 'signed_in', accessToken: token });
  for (const bad of [null, {}, { status: 'opened', number: 7, seconds_left: 1 }, { status: 'signed_in' }, { status: 'signed_in', code_required: true }]) await assert.rejects(check(bad));
  server.status = 401;
  server.body = { error: { code: 'CODE_CHECK_ENDED', message: 'ended' } };
  assert.deepEqual(await m.checkApproval(), { status: 'ended' });
  server.status = 409;
  server.body = { error: { code: 'APPROVALS_WAIT', message: 'wait' } };
  assert.equal(await m.startApproval(), null);
});

test('the phone sends one number for the sign-in it opened', async t => {
  const m = await load(t), server = answering(t);
  const opened = { id, user_agent: null, ip_address: '203.0.113.5', same_network: true, created_at: '2026-12-28T10:00:00Z', expires_at: '2026-12-28T10:02:00Z', numbers: [12, 47, 83] };
  server.body = { data: opened };
  assert.deepEqual(await m.openSignIn(id), { id, userAgent: null, ip: '203.0.113.5', sameNetwork: true, createdAt: opened.created_at, numbers: [12, 47, 83] });
  for (const bad of [{ ...opened, numbers: [12, 47] }, { ...opened, numbers: [1, 2, 3] }, { ...opened, id: '0b0b0b0b-0000-4000-8000-000000000002' }]) {
    server.body = { data: bad };
    await assert.rejects(m.openSignIn(id), /Unexpected/);
  }
  server.body = { data: { id, status: 'approved' } };
  assert.equal(await m.approveSignIn(id, 47), true);
  server.body = { data: { id, status: 'stopped' } };
  assert.equal(await m.approveSignIn(id, 12), false);
  await m.stopSignIn(id);
  assert.deepEqual(server.calls.slice(-3), [`POST /api/account/sign-ins/${id}/approve {"number":47}`, `POST /api/account/sign-ins/${id}/approve {"number":12}`, `POST /api/account/sign-ins/${id}/stop {}`]);
});

test('beside the code: the QR code, then the number, then a new QR code', async t => {
  const m = await load(t);
  const html = approval => m.renderToStaticMarkup(m.createElement(m.SignInWithPhone, { approval, onAskAgain() {} }));
  assert.match(html({ phase: 'waiting', id, address: 'http://192.168.1.20:5699' }), /<svg.*same network as MUM/s);
  const opened = html({ phase: 'opened', id, address: 'https://mum.example', number: 47, endsAt: Date.now() + 98_000 });
  assert.match(opened, />47<.*This runs out in 1:3\d/s);
  assert.doesNotMatch(opened, /<svg/);
  assert.match(html({ phase: 'expired' }), /Show a new QR code/);
});
