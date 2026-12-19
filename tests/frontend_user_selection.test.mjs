import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Picking users in a list: a click ticks or unticks one user, a shift-click
// ticks everyone between the last clicked user and this one. Ticks on users
// that aren't in the list (another page or search) are kept.
const load = () => loadFrontend("export * from './src/lib/userSelection';");

test('user selection', async () => {
  const {nextUserSelection} = await load();
  const order = ['a', 'b', 'c', 'd'];
  const ids = set => [...set].sort();

  assert.deepEqual(ids(nextUserSelection(new Set(), 'b', order, null, false)), ['b']);
  assert.deepEqual(ids(nextUserSelection(new Set(['b']), 'b', order, 'b', false)), []);
  // Shift-click ticks the range either way, keeping what was already ticked.
  assert.deepEqual(ids(nextUserSelection(new Set(['a']), 'd', order, 'b', true)), ['a', 'b', 'c', 'd']);
  assert.deepEqual(ids(nextUserSelection(new Set(), 'a', order, 'c', true)), ['a', 'b', 'c']);
  // A shift-click whose anchor is on another page toggles just this user.
  assert.deepEqual(ids(nextUserSelection(new Set(['x']), 'c', order, 'x', true)), ['c', 'x']);
  // Users ticked on other pages stay ticked.
  assert.deepEqual(ids(nextUserSelection(new Set(['x', 'y']), 'a', order, null, false)), ['a', 'x', 'y']);
  // The input set is never changed.
  const before = new Set(['a']);
  nextUserSelection(before, 'b', order, null, false);
  assert.deepEqual(ids(before), ['a']);
});
