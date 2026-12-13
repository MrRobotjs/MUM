import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';
test('duplicate badge names the original issue when available', async () => {
  const { issueStatusLabel } = await loadFrontend("export { issueStatusLabel } from './src/lib/issues';");
  assert.equal(issueStatusLabel('duplicate', 'open', 42), 'Duplicate of #42');
  assert.equal(issueStatusLabel('duplicate', 'open', null), 'Duplicate');
  assert.equal(issueStatusLabel('wont_fix', 'open', null), 'Not planned');
});
