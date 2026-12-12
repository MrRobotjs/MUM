import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';

test('reported dates switch after 24 hours and use the display timezone for the year', async () => {
  const { issueReportedDate } = await loadFrontend("export { issueReportedDate } from './src/lib/issues';");
  const now = new Date('2026-01-01T12:00:00Z');
  assert.equal(issueReportedDate('2026-01-01T11:00:00Z', 'an hour ago', 'UTC', now), 'reported an hour ago');
  assert.equal(issueReportedDate('2025-12-30T12:00:00Z', '2 days ago', 'UTC', now), 'reported on Dec 30, 2025');
  assert.equal(issueReportedDate('2025-12-30T12:00:00Z', '2 days ago', 'America/Denver', new Date('2025-12-31T15:00:00Z')), 'reported on December 30');
});
