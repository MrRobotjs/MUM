import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';
test('duplicate badge names the original issue when available', async () => {
  const { issueStatusLabel } = await loadFrontend("export { issueStatusLabel } from './src/lib/issues';");
  assert.equal(issueStatusLabel('duplicate', 'backlog', 42), 'Duplicate of #42');
  assert.equal(issueStatusLabel('duplicate', 'backlog', null), 'Duplicate');
  assert.equal(issueStatusLabel('not_planned', 'backlog', null), 'Not planned');
});
