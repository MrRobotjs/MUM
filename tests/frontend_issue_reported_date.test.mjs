import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';

test('issue dates stay relative through 30 days and then use the display calendar', async () => {
  const { issueDate } = await loadFrontend("export { issueDate } from './src/lib/issues';");
  const now = new Date('2026-02-15T12:00:00Z');
  assert.equal(issueDate('2026-02-15T12:00:00Z', 'UTC', now), 'just now');
  assert.equal(issueDate('2026-02-15T11:59:55Z', 'UTC', now), '5s ago');
  assert.equal(issueDate('2026-02-15T11:59:00Z', 'UTC', now), '1m ago');
  assert.equal(issueDate('2026-02-15T11:55:00Z', 'UTC', now), '5m ago');
  assert.equal(issueDate('2026-02-15T07:00:00Z', 'UTC', now), '5h ago');
  assert.equal(issueDate('2026-02-12T12:00:00Z', 'UTC', now), '3d ago');
  assert.equal(issueDate('2026-02-08T12:00:00Z', 'UTC', now), '1w ago');
  assert.equal(issueDate('2026-01-16T12:00:00Z', 'UTC', now), '30d ago');
  assert.equal(issueDate('2026-01-15T12:00:00Z', 'UTC', now), 'on Jan 15');
  assert.equal(issueDate('2025-12-30T12:00:00Z', 'UTC', now), 'on Dec 30, 2025');
  assert.equal(issueDate('2025-12-31T23:00:00Z', 'America/Denver', new Date('2026-02-02T05:00:00Z')), 'on Dec 31, 2025');
  assert.equal(issueDate('2025-12-31T23:00:00Z', 'America/Denver', new Date('2026-01-01T12:00:00Z')), '13h ago');
});
