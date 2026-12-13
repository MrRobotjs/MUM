import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';
test('the close button describes the selected closure reason', async () => {
  const { issueCloseLabel } = await loadFrontend("export { issueCloseLabel } from './src/lib/issues';");
  assert.equal(issueCloseLabel(null), 'Close issue');
  assert.equal(issueCloseLabel('fixed'), 'Close as done');
  assert.equal(issueCloseLabel('not_planned'), 'Close as not planned');
  assert.equal(issueCloseLabel('duplicate'), 'Close as duplicate');
});
