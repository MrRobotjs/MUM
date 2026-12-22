import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/serverWebAddress';");

// Open server goes to the server's own web app, not a page inside MUM: the
// public address when there is one (MUM's own address may only work from
// where MUM runs), and Plex's web app lives under /web.
test('open server uses the public address first and Plex\'s web app path', async () => {
  const {serverWebAddress} = await load();
  assert.equal(serverWebAddress('jellyfin', {url: 'http://10.0.0.2:8096', public_url: 'https://jelly.example.com/'}), 'https://jelly.example.com/');
  assert.equal(serverWebAddress('kavita', {url: 'http://10.0.0.2:5000', public_url: ''}), 'http://10.0.0.2:5000');
  assert.equal(serverWebAddress('kavita', {url: 'http://10.0.0.2:5000', public_url: null}), 'http://10.0.0.2:5000');
  assert.equal(serverWebAddress('plex', {url: 'http://192.168.1.5:32400'}), 'http://192.168.1.5:32400/web');
  assert.equal(serverWebAddress('plex', {url: 'https://example.com/plex/', public_url: ' '}), 'https://example.com/plex/web');
});

test('addresses that are not web links are not opened', async () => {
  const {serverWebAddress} = await load();
  assert.equal(serverWebAddress('kavita', {url: 'javascript:alert(1)'}), null);
  assert.equal(serverWebAddress('kavita', {url: 'not a url'}), null);
  assert.equal(serverWebAddress('kavita', {url: ''}), null);
});

test('the server card opens the server in a new tab and shows its tinted icon', () => {
  const card = readFileSync(new URL('../frontend/src/components/mediaServices/MediaServiceServers.tsx', import.meta.url), 'utf8');
  assert.match(card, /href=\{web\} target="_blank" rel="noopener noreferrer"/);
  assert.doesNotMatch(card, /appLinks\.server\(/);
  assert.match(card, /<span style=\{serverColorStyle\(service\.id, server\.color\)\}>\s*<ServerIcon serviceType=\{service\.id\}/);
});
