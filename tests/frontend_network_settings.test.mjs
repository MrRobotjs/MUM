import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { loadFrontend } from './frontendLoader.mjs';

const read = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const saved = { public_address: 'https://mum.example.com', listen: '127.0.0.1:5699', running_listen: '127.0.0.1:5699', trusted_proxies: ['10.0.0.1', '172.16.0.0/12'], secure_cookies: false, open_browser: true, frame_sites: [], docker: false, fixed_by: { listen: null, trusted_proxies: null, secure_cookies: null }, restart_needed: [] };

test('people type an address without http or https', async () => {
  const m = await loadFrontend("export * from './src/lib/publicAddress';");
  for (const [typed, want] of Object.entries({
    'mum.example.com': 'https://mum.example.com', 'm': 'https://m', 'mum.example.com:8443': 'https://mum.example.com:8443',
    '192.168.1.20:5699': 'http://192.168.1.20:5699', '203.0.113.7': 'http://203.0.113.7', 'nas:5699': 'http://nas:5699', 'mum.local': 'http://mum.local', 'localhost:5699': 'http://localhost:5699', '[fd12::1]:5699': 'http://[fd12::1]:5699',
    'https://192.168.1.20': 'https://192.168.1.20', 'HTTP://mum.example.com': 'http://mum.example.com', ' ': '', 'https://': '',
  })) assert.equal(m.fullAddress(typed), want, typed);
  assert.deepEqual(m.splitAddress('https://mum.example.com'), { scheme: 'https://', rest: 'mum.example.com' });
  const input = read('components/settings/PublicAddressInput.tsx');
  assert.match(input, /aria-label="http or https"/);
  for (const page of ['pages/AdminSettingsNetworkPage.tsx', 'pages/SetupAppConfigPage.tsx']) assert.match(read(page), /<PublicAddressInput /);
});

test('network settings keep an address that was not changed', async () => {
  const m = await loadFrontend("export * from './src/lib/networkSettings';");
  const form = m.networkForm(saved);
  assert.deepEqual(m.networkPayload(form, saved), { public_address: saved.public_address, listen: saved.listen, trusted_proxies: saved.trusted_proxies, secure_cookies: false, open_browser: true, frame_sites: [] });
  assert.equal(m.networkPayload({ ...form, reach: 'network', port: ' 8080 ' }, saved).listen, '0.0.0.0:8080');
  for (const [listen, reach] of Object.entries({ '0.0.0.0:1': 'network', ':1': 'network', '[::]:1': 'network', 'localhost:1': 'computer', '[::1]:1': 'computer', '192.168.1.5:1': 'address' })) {
    assert.equal(m.reachOf(listen), reach, listen);
    assert.equal(m.listenFrom(m.networkForm({ ...saved, listen }), listen), listen);
  }
  assert.deepEqual(m.networkPayload({ ...form, trustedProxies: '127.0.0.1,10.0.0.0/8  ::1' }, saved).trusted_proxies, ['127.0.0.1', '10.0.0.0/8', '::1']);
});

test('websites that may show MUM are only sent while that is allowed', async () => {
  const m = await loadFrontend("export * from './src/lib/networkSettings';");
  const form = { ...m.networkForm(saved), allowFrames: true, frameSites: 'dashboard.example.com, http://192.168.1.20:8080' };
  assert.deepEqual(m.networkPayload(form, saved).frame_sites, ['https://dashboard.example.com', 'http://192.168.1.20:8080']);
  assert.deepEqual(m.networkPayload({ ...form, allowFrames: false }, saved).frame_sites, []);
  assert.deepEqual(m.networkProblems(form), {});
  assert.match(m.networkProblems({ ...form, frameSites: ' , ' }).frameSites, /at least one website/);
  for (const port of ['', '0', '65536', '56a', '-1']) assert.match(m.networkProblems({ ...form, port }).port, /1 to 65535/, port);
});

test('a proxy is added to the list once', async () => {
  const m = await loadFrontend("export * from './src/lib/networkSettings';");
  assert.equal(m.withProxy('', '172.18.0.1'), '172.18.0.1');
  assert.equal(m.withProxy(' 10.0.0.1, ', '172.18.0.1'), '10.0.0.1, 172.18.0.1');
  assert.equal(m.withProxy('10.0.0.1 172.18.0.1', '172.18.0.1'), '10.0.0.1, 172.18.0.1');
  assert.equal(m.listsProxy('10.0.0.1 172.18.0.1', '172.18.0.1'), true);
  assert.equal(m.listsProxy('172.18.0.11', '172.18.0.1'), false);
});

test('what waits for a restart is named and marked', async () => {
  const m = await loadFrontend("export * from './src/lib/networkSettings';");
  assert.deepEqual(m.waitingForRestart(saved), []);
  assert.deepEqual(m.waitingForRestart({ ...saved, listen: '127.0.0.1:5700', restart_needed: ['listen', 'secure_cookies'] }), ['Port', 'Secure Cookies']);
  assert.deepEqual(m.waitingForRestart({ ...saved, listen: '0.0.0.0:5700', restart_needed: ['listen'] }), ['Who can reach MUM', 'Port']);
  const page = read('pages/AdminSettingsNetworkPage.tsx');
  assert.match(page, /docker compose restart/);
  assert.match(page, /Managed by Docker\. Change it under/);
  // Settings used right away have no badge.
  assert.doesNotMatch(page, /id="(public_address|open_browser|allow_frames)" badge/);
  assert.match(read('hooks/useSettings.ts'), /refreshInterval: \(latest\) => \(latest\?\.data\.restart_needed\.length \? 5000 : 0\)/);
  assert.match(read('pages/AdminSettingsGeneralPage.tsx'), /to="\/admin\/settings\/network"/);
  assert.match(read('pages/AdminSettingsInfoPage.tsx'), /<LogLevelCard /);
});
