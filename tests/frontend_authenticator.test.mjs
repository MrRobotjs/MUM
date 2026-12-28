import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

const load = async t => {
  // React's server renderer opens a channel that would keep the test running.
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  return loadFrontend(`export * from './src/lib/authenticator'; export { QrCode } from './src/components/ui/qr-code'; export { renderToStaticMarkup } from 'react-dom/server'; export { createElement } from 'react'; export { missingText, AuthenticatorRequirementFields } from './src/components/settings/AuthenticatorRequirementCard';`, { mock: { filter: /@tanstack\/react-router/, module: () => `import {createElement} from 'react';export const Link=p=>createElement('a',{href:p.to},p.children);export const useNavigate=()=>()=>{};` } });
};

function answering(t) {
  const before = globalThis.fetch, beforeWindow = globalThis.window;
  t.after(() => { globalThis.fetch = before; globalThis.window = beforeWindow; });
  globalThis.window = { location: { origin: 'https://mum.example' }, sessionStorage: { setItem() {} } };
  const state = { calls: [], status: 200, body: {} };
  globalThis.fetch = async (request) => {
    state.calls.push({ url: new URL(request.url).pathname, method: request.method, body: request.method === 'GET' ? null : await request.text() });
    return new Response(JSON.stringify(state.body), { status: state.status, headers: { 'Content-Type': 'application/json' } });
  };
  return state;
}

test('a sign-in that waits for a code is never read as signed in', async t => {
  const { parseSignIn } = await load(t);
  assert.deepEqual(parseSignIn({ access_token: 'T'.repeat(43) }), { status: 'signed_in', accessToken: 'T'.repeat(43) });
  assert.deepEqual(parseSignIn({ code_required: true, code_expires_at: '2026-12-28T10:00:00Z' }), { status: 'code_required' });
  assert.deepEqual(parseSignIn({ code_required: true, set_up_required: true }), { status: 'set_up_required' });
  for (const bad of [null, {}, { code_required: 'yes' }, { access_token: 'short' }]) assert.throws(() => parseSignIn(bad), /access token/);
});

test('entered codes are sent once and explained when refused', async t => {
  const m = await load(t), server = answering(t);
  server.body = { data: { access_token: 'T'.repeat(43) } };
  assert.equal(await m.enterSignInCode('123456'), 'T'.repeat(43));
  assert.deepEqual(server.calls, [{ url: '/api/auth/code', method: 'POST', body: '{"code":"123456"}' }]);
  const refused = async (status, code) => {
    server.status = status;
    server.body = { error: { code, message: 'server text' } };
    return m.enterSignInCode('123456').then(() => assert.fail('accepted'), error => error);
  };
  let error = await refused(403, 'CODE_INVALID');
  assert.equal(m.codeProblem(error), m.wrongCodeText);
  assert.equal(m.codeProblem(error, true), m.wrongRecoveryCodeText);
  assert.match(m.codeProblem(await refused(429, 'CODES_WAITING')), /Wait at least 15 minutes/);
  assert.match(m.codeProblem(await refused(503, 'AUTHENTICATOR_KEY_MISSING')), /authenticator\.key/);
  error = await refused(401, 'CODE_CHECK_ENDED');
  assert.equal(m.errorCode(error), 'CODE_CHECK_ENDED');
  assert.equal(m.codeProblem(await refused(500, 'OTHER')), 'server text');
});

test('authenticator app answers are checked before use', async t => {
  const m = await load(t), server = answering(t);
  const on = { enabled: true, enabled_at: '2026-12-28T10:00:00Z', recovery_codes_left: 9, confirm_with: 'password', required: false };
  assert.deepEqual(m.parseAuthenticator(on), { enabled: true, enabledAt: on.enabled_at, recoveryCodes: 9, confirmWith: 'password', required: false });
  for (const bad of [null, { ...on, enabled_at: null }, { ...on, enabled: false }, { ...on, recovery_codes_left: -1 }, { ...on, confirm_with: 'magic' }, { ...on, required: undefined }]) assert.throws(() => m.parseAuthenticator(bad), /Unexpected/);
  const secret = 'GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ', address = `otpauth://totp/MUM:june?secret=${secret}&issuer=MUM`;
  server.body = { data: { secret, address, expires_at: '2026-12-28T10:00:00Z' } };
  assert.deepEqual(await m.startAuthenticatorSetup({ current_password: 'a long password' }), { secret, address });
  // Nothing but an authenticator address becomes a QR code or a link.
  server.body = { data: { secret, address: 'https://evil.example' } };
  await assert.rejects(m.startAuthenticatorSetup({}), /Unexpected/);
  server.body = { data: { recovery_codes: ['k7mq-2xhd', '9wpt-c4vb'] } };
  assert.deepEqual(await m.turnOnAuthenticator('123456'), ['k7mq-2xhd', '9wpt-c4vb']);
  assert.equal(server.calls.at(-1).url, '/api/account/authenticator/turn-on');
  server.body = { data: { recovery_codes: ['<b>'] } };
  await assert.rejects(m.makeRecoveryCodes('123456'), /Unexpected/);
  server.body = { data: { enabled: false, enabled_at: null } };
  await m.turnOffUserAuthenticator('0b0b0b0b-0000-4000-8000-000000000001', 'a long password');
  assert.deepEqual(server.calls.at(-1), { url: '/api/users/0b0b0b0b-0000-4000-8000-000000000001/authenticator/turn-off', method: 'POST', body: '{"current_owner_password":"a long password"}' });
});

test('the QR code is drawn from the address, dark on white', async t => {
  const m = await load(t);
  const svg = text => m.renderToStaticMarkup(m.createElement(m.QrCode, { text, label: 'Scan this' }));
  const drawn = svg('otpauth://totp/MUM:june?secret=GEZDGNBVGY3TQOJQ&issuer=MUM');
  assert.match(drawn, /aria-label="Scan this"/);
  assert.match(drawn, /fill="#fff".*fill="#000"/);
  // The finder pattern in the corner, after the two light squares around it.
  assert.match(drawn, /d="M2 2h7v1H2z/);
  assert.notEqual(drawn, svg('otpauth://totp/MUM:alex?secret=GEZDGNBVGY3TQOJQ&issuer=MUM'));
});

test('setting one up while signing in gives the codes and the session together', async t => {
  const m = await load(t), server = answering(t);
  const secret = 'GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ', address = `otpauth://totp/MUM:june?secret=${secret}&issuer=MUM`;
  server.body = { data: { secret, address, expires_at: '2026-12-28T10:00:00Z' } };
  assert.deepEqual(await m.setUpAtSignIn(), { secret, address });
  await m.setUpAtSignIn('my mum password');
  assert.equal(server.calls.pop().body, '{"current_password":"my mum password"}');
  server.body = { data: { access_token: 'T'.repeat(43), recovery_codes: ['k7mq-2xhd'] } };
  assert.deepEqual(await m.turnOnAtSignIn('123456'), { accessToken: 'T'.repeat(43), codes: ['k7mq-2xhd'] });
  assert.deepEqual(server.calls.map(call => [call.url, call.body]), [['/api/auth/code/set-up', '{}'], ['/api/auth/code/set-up/turn-on', '{"code":"123456"}']]);
  server.body = { data: { access_token: 'T'.repeat(43) } };
  await assert.rejects(m.turnOnAtSignIn('123456'), /Unexpected recovery codes/);
  server.body = { data: { enabled: false, signed_out: true } };
  assert.equal(await m.turnOffAuthenticator('123456'), true);
});

test('choosing who has to use one says how many it asks, and needs your own', async t => {
  const m = await load(t), missing = { administrators: 1, admin_roles: 0, everyone: 24 };
  assert.equal(m.missingText('nobody', missing), null);
  assert.match(m.missingText('administrators', missing), /^1 administrator hasn’t set one up yet\./);
  assert.match(m.missingText('admin_roles', missing), /has set one up/);
  assert.match(m.missingText('everyone', missing), /^24 people haven’t/);
  const html = (value, saved, isOwner = true) => m.renderToStaticMarkup(m.createElement(m.AuthenticatorRequirementFields, { value, saved: { authenticatorRequiredFor: 'nobody', authenticatorsMissing: missing, ownAuthenticator: true, ...saved }, disabled: false, isOwner, onChange() {} }));
  const buttons = text => text.match(/<button[^>]*role="radio"[^>]*>/g).map(tag => / disabled=""/.test(tag));
  assert.deepEqual(buttons(html('nobody')), [false, false, false, false]);
  const without = html('nobody', { ownAuthenticator: false });
  assert.deepEqual(buttons(without), [false, true, true, true]);
  assert.match(without, /set up your own authenticator app/);
  const helper = html('administrators', {}, false);
  assert.deepEqual(buttons(helper), [true, true, true, true]);
  assert.match(helper, /Only the owner can change this/);
  // What is saved can still be chosen again, and turned off.
  assert.deepEqual(buttons(html('everyone', { ownAuthenticator: false, authenticatorRequiredFor: 'everyone' })), [false, true, true, false]);
});
