import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

test('session lengths are whole days in range', async () => {
  const { sessionLengthProblem } = await loadFrontend("export * from './src/lib/sessionSettings';");
  assert.equal(sessionLengthProblem({ idleDays: 7, maxDays: 30 }), null);
  assert.equal(sessionLengthProblem({ idleDays: 90, maxDays: 365 }), null);
  for (const idleDays of [0, 91, 1.5, NaN]) assert.match(sessionLengthProblem({ idleDays, maxDays: 365 }), /1 to 90/);
  for (const maxDays of [0, 366, 2.5]) assert.match(sessionLengthProblem({ idleDays: 1, maxDays }), /1 to 365/);
  assert.match(sessionLengthProblem({ idleDays: 31, maxDays: 30 }), /longer than the maximum/);
});

test('sessions are with the sign-in settings and the cookie note is on Network', async () => {
  const read = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
  assert.match(read('pages/AdminSettingsUserGeneralPage.tsx'), /<SignInSettingsCard[\s\S]*<SessionSettingsCard[\s\S]*<ProfilesSettingCard/);
  assert.doesNotMatch(read('pages/AdminSettingsGeneralPage.tsx'), /session_idle_days|https_detected/);
  const { cookieStatus } = await loadFrontend("export * from './src/lib/networkSettings';");
  const saved = { https_detected: false, secure_cookies: false, restart_needed: [] };
  assert.equal(cookieStatus({ ...saved, https_detected: true }, true).ok, true);
  assert.match(cookieStatus(saved, false).text, /fine on your own network/);
  assert.deepEqual([cookieStatus(saved, true).ok, /Trusted Proxies/.test(cookieStatus(saved, true).text)], [false, true]);
  // The warning names the address to add, and stops asking once it's saved or trusted.
  const proxied = { ...saved, connected_from: '172.18.0.1', proxy_trust: 'no' };
  assert.equal(cookieStatus(proxied, true).add, '172.18.0.1');
  assert.match(cookieStatus({ ...proxied, proxy_trust: 'after_restart' }, true).text, /Restart MUM/);
  assert.match(cookieStatus({ ...proxied, proxy_trust: 'yes' }, true).text, /X-Forwarded-Proto/);
  for (const [trust, https] of [['after_restart', true], ['yes', true], ['no', false]]) assert.equal(cookieStatus({ ...proxied, proxy_trust: trust }, https).add, undefined);
  assert.match(cookieStatus({ ...saved, secure_cookies: true }, false).text, /always marked secure/);
  // Turned on but not used until the restart.
  assert.match(cookieStatus({ ...saved, secure_cookies: true, restart_needed: ['secure_cookies'] }, false).text, /plain http/);
});

// Where an address can be reached from decides the warnings on invite links
// and on the Public Address field.
test('public address reach and warnings', async () => {
  const m = await loadFrontend("export * from './src/lib/publicAddress';");
  const reach = {
    'http://localhost:5699': 'local', 'http://127.0.0.1:5699': 'local', 'http://192.168.1.10:5699': 'local', 'http://10.0.0.5': 'local',
    'http://172.20.1.1': 'local', 'http://100.101.1.2': 'local', 'http://mum.local': 'local', 'http://nas': 'local', 'http://[::1]:5699': 'local',
    'http://[fd12::1]': 'local', 'http://203.0.113.7:5699': 'ip', 'http://[2001:db8::1]': 'ip', 'https://mum.example.com': 'domain', 'http://172.32.0.1': 'ip',
  };
  for (const [address, want] of Object.entries(reach)) assert.equal(m.addressReach(address), want, address);
  for (const bad of ['', 'mum.example.com', 'ftp://example.com', 'not a url']) assert.equal(m.addressReach(bad), null, bad);
  assert.match(m.inviteLinkWarning('http://192.168.1.10:5699/invite/abc'), /only works on your own network/);
  assert.match(m.inviteLinkWarning('http://203.0.113.7:5699/invite/abc'), /IP address/);
  assert.equal(m.inviteLinkWarning('https://mum.example.com/invite/abc'), null);
  assert.deepEqual(m.publicAddressNotes(''), []);
  assert.deepEqual(m.publicAddressNotes('https://mum.example.com'), []);
  assert.match(m.publicAddressNotes('http://mum.example.com').join(' '), /https:\/\//);
  assert.match(m.publicAddressNotes('https://example.com/mum').join(' '), /without a path/);
  assert.match(m.publicAddressNotes('http://192.168.1.10:5699').join(' '), /your own network/);
  const ip = m.publicAddressNotes('http://203.0.113.7').join(' ');
  assert.match(ip, /IP address/);
  assert.match(ip, /https:\/\//);
  assert.match(m.publicAddressNotes('mum.example.com').join(' '), /domain or an IP address/);
});
