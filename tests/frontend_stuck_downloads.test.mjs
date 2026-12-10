import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/stuckDownloads';");
const settings = (extra = {}) => ({enabled: true, dry_run: true, strikes: 3, max_size_gb: 25, max_download_minutes: 120, search_again: true, remove_failed_imports: false, interval_minutes: 10, ...extra});
const run = (extra = {}) => ({started_at: '2026-12-10T10:00:00.123456789Z', finished_at: '2026-12-10T10:00:01.5Z', checked: 4, struck: 1, removed: 0, failed_imports: 1, code: 'checked', message: '', ...extra});
const item = (extra = {}) => ({title: 'Some.Release.1080p', strikes: 2, failed_import: false, ...extra});
const removal = (extra = {}) => ({title: 'Old.Release.720p', reason: 'stalled', outcome: 'would_remove', strikes: 3, occurred_at: '2026-12-10T09:50:00Z', ...extra});
const view = (extra = {}) => ({...settings(), server_id: 3, revision: 2, state: 'scheduled', next_run_at: '2026-12-10T10:10:00Z', last_finished_at: '2026-12-10T10:00:01.5Z',
  runs: [run()], items: [item()], removals: [removal()], ...extra});

test('Stuck downloads adapters', async t => {
  const a = await load();

  await t.test('views are strict and copy only known fields', () => {
    assert.deepEqual(a.parseStuckDownloads({...view(), extra: 1, runs: [{...run(), secret: 'x'}], items: [{...item(), download_id: 'hash'}]}), view());
    assert.equal(a.parseStuckDownloads(view({revision: 0, enabled: false, state: 'off', next_run_at: null, runs: [], items: [], removals: []})).revision, 0);
    for (const bad of [view({state: 'waiting'}), view({strikes: 0}), view({strikes: 11}), view({interval_minutes: 4}), view({max_size_gb: 0}), view({max_download_minutes: -1}),
      view({next_run_at: 'soon'}), view({runs: [run({code: 'odd'})]}), view({items: [item({title: 'x'.repeat(301)})]}), view({removals: [removal({reason: 'slow'})]}),
      view({removals: [removal({outcome: 'kept'})]}), view({server_id: 0}), view({dry_run: 'yes'}), view({state: 'toString'})])
      assert.throws(() => a.parseStuckDownloads(bad));
    assert.throws(() => a.parseStuckDownloadsList({servers: [view(), view()]}));
    assert.equal(a.parseStuckDownloadsList({servers: [view(), view({server_id: 4})]}).length, 2);
  });

  await t.test('values are checked before saving', () => {
    assert.equal(a.stuckProblem(settings()), null);
    assert.match(a.stuckProblem(settings({strikes: Number.NaN})), /outside/);
    assert.match(a.stuckProblem(settings({interval_minutes: 1})), /outside/);
  });

  await t.test('unsaved defaults always count as a change', () => {
    const saved = a.parseStuckDownloads(view());
    assert.equal(a.stuckChanged(saved, a.stuckValues(saved)), false);
    assert.equal(a.stuckChanged(saved, {...a.stuckValues(saved), strikes: 4}), true);
    assert.equal(a.stuckChanged({...saved, revision: 0}, a.stuckValues(saved)), true);
  });

  await t.test('turning on removal needs a confirmation', () => {
    const saved = a.parseStuckDownloads(view());
    assert.equal(a.startsRemoving(saved, settings({dry_run: false})), true);
    assert.equal(a.startsRemoving(saved, settings({dry_run: false, enabled: false})), false);
    assert.equal(a.startsRemoving(saved, settings()), false);
    const removing = a.parseStuckDownloads(view({dry_run: false}));
    assert.equal(a.startsRemoving(removing, settings({dry_run: false, strikes: 5})), false);
    assert.equal(a.startsRemoving({...removing, enabled: false}, settings({dry_run: false})), true);
  });

  await t.test('summaries say what each check does', () => {
    assert.equal(a.describeStuckDownloads(settings()), 'Lists downloads stuck for 3 checks in a row, every 10 minutes; nothing is removed');
    assert.equal(a.describeStuckDownloads(settings({dry_run: false, strikes: 1, interval_minutes: 60})), 'Removes downloads stuck for 1 check, every hour, and searches again');
    assert.equal(a.describeStuckDownloads(settings({dry_run: false, search_again: false, remove_failed_imports: true})),
      'Removes downloads stuck for 3 checks in a row and failed imports, every 10 minutes');
  });
});
