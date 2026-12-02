import test from 'node:test';
import assert from 'node:assert/strict';
import {loadFrontend} from './frontendLoader.mjs';

test('server colors stay scoped to their service and reject invalid values', async () => {
  const {serverColorStyle} = await loadFrontend("export {serverColorStyle} from './src/lib/serverColor';");
  assert.equal(serverColorStyle('plex', ''), undefined);
  assert.equal(serverColorStyle('plex', 'red'), undefined);
  assert.equal(serverColorStyle('plex', '#123456;bad'), undefined);
  assert.equal(serverColorStyle('plex', '#2dd4bf')['--color-plex'], '#2dd4bf');
  assert.equal(serverColorStyle('jellyfin', '#ff0000')['--color-plex'], undefined);
  assert.match(serverColorStyle('plex', '#2dd4bf')['--color-plex-700'], /^color-mix/);
});
