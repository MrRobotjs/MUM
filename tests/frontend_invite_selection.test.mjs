import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

const { inviteActions } = await loadFrontend("export * from './src/lib/inviteSelection'");
const on = { id: 1, is_active: true }, off = { id: 2, is_active: false }, away = { id: 3, is_active: false, is_archived: true };
const all = { edit: true, revoke: true };

test('only actions that change a chosen invite are offered', () => {
  assert.deepEqual(inviteActions([on], all), { enable: [], disable: [1], archive: [1], purge: [] });
  assert.deepEqual(inviteActions([on, off], all), { enable: [2], disable: [1], archive: [1, 2], purge: [] });
  assert.deepEqual(inviteActions([away], all), { enable: [], disable: [], archive: [], purge: [3] });
});

test('actions follow what the role allows', () => {
  assert.deepEqual(inviteActions([on, off, away], { edit: true, revoke: false }), { enable: [2], disable: [], archive: [], purge: [] });
  assert.deepEqual(inviteActions([on, off, away], { edit: false, revoke: true }), { enable: [], disable: [1], archive: [1, 2], purge: [3] });
});
