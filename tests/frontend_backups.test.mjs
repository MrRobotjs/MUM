import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { loadFrontend } from './frontendLoader.mjs';

const settings = { automatic: true, frequency: 'day', time: '04:00', keep: 7, pictures: false, protected: false, revision: 3 };
const location = { folder: '/srv/mum/backups', default: true, docker: false, same_disk: true, problem: null };

test('the backup settings send the folder only outside Docker, and a password only when there is a new one', async () => {
  const m = await loadFrontend("export * from './src/lib/backups';");
  const form = m.backupForm(settings, location);
  assert.deepEqual(m.backupPayload(form, settings, location), { automatic: true, frequency: 'day', time: '04:00', keep: 7, pictures: false, protected: false, folder: '/srv/mum/backups', revision: 3 });
  assert.equal('folder' in m.backupPayload(form, settings, { ...location, docker: true }), false);
  const typed = { ...form, protected: true, password: 'correct horse battery', again: 'correct horse battery' };
  assert.equal(m.backupPayload(typed, settings, location).password, 'correct horse battery');
  assert.equal('password' in m.backupPayload({ ...typed, protected: false }, settings, location), false);
});

test('a new backup password is long enough and typed twice', async () => {
  const m = await loadFrontend("export * from './src/lib/backups';");
  const form = { ...m.backupForm(settings, location), protected: true };
  assert.ok(m.backupProblems(form, settings).password, 'turning it on needs a password');
  assert.deepEqual(m.backupProblems(form, { ...settings, protected: true }), {}, 'leaving it empty keeps the one there is');
  assert.ok(m.backupProblems({ ...form, password: 'short', again: 'short' }, settings).password);
  assert.ok(m.backupProblems({ ...form, password: 'correct horse battery', again: 'correct horse' }, { ...settings, protected: true }).password);
  assert.ok(m.backupProblems({ ...form, again: 'only the second one' }, { ...settings, protected: true }).password);
  assert.deepEqual(m.backupProblems({ ...form, password: 'correct horse battery', again: 'correct horse battery' }, settings), {});
  assert.ok(m.backupProblems({ ...form, protected: false, time: '' }, settings).time);
});

test('the page always shows where backups go, and in Docker says where to change it', () => {
  const page = readFileSync(new URL('../frontend/src/pages/AdminSettingsBackupsPage.tsx', import.meta.url), 'utf8');
  assert.match(page, /title="Backup location"/);
  assert.match(page, /readOnly=\{location\.docker\}/);
  assert.match(page, /Managed by Docker.*add or change the line/);
  for (const path of ['../deploy/docker/docker-compose.yml']) assert.match(readFileSync(new URL(path, import.meta.url), 'utf8'), /:\/data\/backups/);
});

test('the Backups page opens with Make Backups', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'; export * from './src/lib/rolePermissions';");
  assert.equal(m.canOpenPage('/admin/settings/backups', p => p === 'make_backups'), true);
  assert.equal(m.canOpenPage('/admin/settings/backups', p => p === 'system_settings'), false);
  assert.equal(m.canOpenPage('/admin/settings', p => p === 'make_backups'), true);
  assert.ok(m.SETTINGS_PERMISSIONS.some(p => p.id === 'make_backups' && p.parent === 'manage_settings'));
});

test('the backup among the jobs says when it runs and how the last one went', async () => {
  const { backupJob } = await loadFrontend("export * from './src/lib/backups';");
  const none = { settings, next_run_at: '2026-12-31T11:00:00Z', backups: [], last_failure: null };
  assert.deepEqual(backupJob(none), { schedule: 'Daily at 04:00', outcome: 'Never run', lastRun: null });
  assert.equal(backupJob({ ...none, settings: { ...settings, frequency: 'week' } }).schedule, 'Every Monday at 04:00');
  assert.equal(backupJob({ ...none, settings: { ...settings, automatic: false }, next_run_at: null }).schedule, 'Run now only');
  assert.equal(backupJob({ ...none, settings: null }).schedule, 'Set by the owner');
  const made = [{ made_at: '2026-12-30T11:00:00Z' }, { made_at: '2026-12-29T11:00:00Z' }];
  assert.deepEqual(backupJob({ ...none, backups: made }), { schedule: 'Daily at 04:00', outcome: 'Succeeded', lastRun: '2026-12-30T11:00:00Z' });
  const failed = backupJob({ ...none, backups: made, last_failure: { at: '2026-12-31T11:00:00Z', reason: 'scheduled', problem: 'disk_full' } });
  assert.deepEqual([failed.outcome, failed.lastRun], ['Failed', '2026-12-31T11:00:00Z']);
  const jobs = readFileSync(new URL('../frontend/src/pages/AdminSettingsJobsPage.tsx', import.meta.url), 'utf8');
  assert.match(jobs, /canBackUp && <BackupJobRow \/>/);
});
