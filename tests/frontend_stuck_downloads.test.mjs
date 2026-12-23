import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/stuckDownloads';");
const settings = (extra = {}) => ({enabled: true, dry_run: true, strikes: 3, max_size_gb: 25, max_download_minutes: 120, search_again: true, remove_failed_imports: false, interval_minutes: 10, ...extra});
const run = (extra = {}) => ({started_at: '2026-12-10T10:00:00.123456789Z', finished_at: '2026-12-10T10:00:01.5Z', checked: 4, struck: 1, removed: 0, failed_imports: 1, code: 'checked', message: '', ...extra});
const media = {name: '', detail: '', poster_url: null};
const item = (extra = {}) => ({title: 'Some.Release.1080p', strikes: 2, failed_import: false, note: '', first_seen_at: '2026-12-10T09:00:00Z', checked_at: '2026-12-10T10:00:00Z', ...media, ...extra});
const removal = (extra = {}) => ({title: 'Old.Release.720p', reason: 'stalled', outcome: 'would_remove', strikes: 3, occurred_at: '2026-12-10T09:50:00Z', note: '', ...media, ...extra});
const view = (extra = {}) => ({...settings(), app_id: 3, revision: 2, state: 'scheduled', next_run_at: '2026-12-10T10:10:00Z', last_finished_at: '2026-12-10T10:00:01.5Z',
  runs: [run()], items: [item()], removals: [removal()], ...extra});

test('Stuck downloads adapters', async t => {
  const a = await load();

  await t.test('views are strict and copy only known fields', () => {
    assert.deepEqual(a.parseStuckDownloads({...view(), extra: 1, runs: [{...run(), secret: 'x'}], items: [{...item(), download_id: 'hash'}]}), view());
    assert.equal(a.parseStuckDownloads(view({revision: 0, enabled: false, state: 'off', next_run_at: null, runs: [], items: [], removals: []})).revision, 0);
    for (const bad of [view({state: 'waiting'}), view({strikes: 0}), view({strikes: 11}), view({interval_minutes: 4}), view({max_size_gb: 0}), view({max_download_minutes: -1}),
      view({next_run_at: 'soon'}), view({runs: [run({code: 'odd'})]}), view({items: [item({title: 'x'.repeat(301)})]}), view({removals: [removal({reason: 'slow'})]}),
      view({removals: [removal({outcome: 'kept'})]}), view({items: [item({note: 'x'.repeat(301)})]}), view({removals: [removal({note: 7})]}), view({app_id: 0}), view({dry_run: 'yes'}), view({state: 'toString'})])
      assert.throws(() => a.parseStuckDownloads(bad));
    assert.throws(() => a.parseStuckDownloadsList({apps: [view(), view()]}));
    assert.equal(a.parseStuckDownloadsList({apps: [view(), view({app_id: 4})]}).length, 2);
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

  await t.test('the tab counts only edited values as unsaved', () => {
    const saved = a.parseStuckDownloads(view());
    assert.equal(a.stuckEdited(saved, a.stuckValues(saved)), false);
    assert.equal(a.stuckEdited({...saved, revision: 0}, a.stuckValues(saved)), false, 'defaults nobody changed hold nothing');
    assert.equal(a.stuckEdited(saved, {...a.stuckValues(saved), dry_run: false}), true);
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

  await t.test('stuck downloads say when they were first seen and last checked', () => {
    for (const bad of [item({first_seen_at: 'soon'}), item({checked_at: undefined})])
      assert.throws(() => a.parseStuckDownloads(view({items: [bad]})));
  });

  await t.test('a download says how close it is to being removed', () => {
    const live = settings({dry_run: false, search_again: true, remove_failed_imports: true});
    assert.equal(a.stuckProgress(item(), live, 'Sonarr'), '2 of 3 checks without progress. One more check like this and it’s removed, then a new copy is searched for.');
    assert.equal(a.stuckProgress(item({strikes: 1}), {...live, search_again: false}, 'Sonarr'), '1 of 3 checks without progress. 2 more checks like this and it’s removed.');
    assert.equal(a.stuckProgress(item({failed_import: true, strikes: 1}), live, 'Sonarr'), '1 of 3 checks still not imported. 2 more checks like this and it’s removed, then a new copy is searched for.');
    assert.equal(a.stuckProgress(item(), settings(), 'Sonarr'), '2 of 3 checks without progress. One more check like this and it would be removed, but this is a dry run, so it’s only listed.');
    assert.match(a.stuckProgress(item({failed_import: true, strikes: 0}), settings(), 'Sonarr'), /^Listed only: .*sorted out in Sonarr, .*Remove failed imports is off/);
    assert.equal(a.stuckProgress(item(), settings({enabled: false}), 'Sonarr'), 'Nothing: Stuck downloads is off, so this is what the last check found and nothing is removed.');
  });

  await t.test('each removal outcome is explained', () => {
    for (const outcome of ['removed', 'would_remove', 'gone', 'failed', 'unconfirmed']) assert.ok(a.STUCK_OUTCOME_NOTES[outcome]);
  });

  await t.test('notes say why, and are kept', () => {
    const parsed = a.parseStuckDownloads(view({items: [item({note: 'Episode wasn’t matched'})], removals: [removal({note: 'The download is stalled'})]}));
    assert.equal(parsed.items[0].note, 'Episode wasn’t matched');
    assert.equal(parsed.removals[0].note, 'The download is stalled');
  });

  await t.test('release names read as the title and year', () => {
    assert.deepEqual(a.releaseName('Diary of a Wimpy Kid Dog Days 2012 1080p HMAX WEB-DL DDP5 1 H 264-BLOOM'), {name: 'Diary of a Wimpy Kid Dog Days', detail: '2012'});
    assert.deepEqual(a.releaseName('Fountain.of.Youth.2025.1080p.ATVP.WEB-DL.H.264-EniaHD'), {name: 'Fountain of Youth', detail: '2025'});
    assert.deepEqual(a.releaseName('Thunderbolts.2025.1080p.WEBRip.x264.Dual.YG⭐'), {name: 'Thunderbolts', detail: '2025'});
    assert.deepEqual(a.releaseName('Blade.Runner.2049.2017.2160p.UHD.BluRay'), {name: 'Blade Runner 2049', detail: '2017'});
    assert.deepEqual(a.releaseName('The.Bear.S03E04.1080p.WEB.h264-ETHEL'), {name: 'The Bear', detail: 'S03E04'});
    assert.deepEqual(a.releaseName('Severance.S02.2160p.ATVP.WEB-DL'), {name: 'Severance', detail: 'S02'});
    assert.deepEqual(a.releaseName('Some.Release.1080p'), {name: 'Some.Release.1080p', detail: ''});
    assert.deepEqual(a.releaseName('2012.2009.1080p.BluRay'), {name: '2012', detail: '2009'});
    assert.deepEqual(a.releaseName('Percy Jackson and the Olympians / Season: 3 / Episodes: 1-6 of 8 [2026, USA, fantasy, action, adventure, family, WEB-DL 1080p] MVO (HDRezka, Red Head'),
      {name: 'Percy Jackson and the Olympians', detail: 'S03'});
    assert.deepEqual(a.releaseName('Some Show Season 2 Complete 1080p WEB'), {name: 'Some Show', detail: 'S02'});
    assert.deepEqual(a.releaseName('The Movie [2019, 1080p]'), {name: 'The Movie', detail: '2019'});
  });

  await t.test('recent actions from every server, newest first', () => {
    const one = a.parseStuckDownloads(view({removals: [removal({title: 'A', occurred_at: '2026-12-10T09:00:00Z'}), removal({title: 'C', occurred_at: '2026-12-08T09:00:00Z'})]}));
    const two = a.parseStuckDownloads(view({app_id: 4, removals: [removal({title: 'B', occurred_at: '2026-12-09T09:00:00+02:00'})]}));
    assert.deepEqual(a.recentStuckActions([one, two]).map(r => [r.title, r.app_id]), [['A', 3], ['B', 4], ['C', 3]]);
    assert.deepEqual(a.recentStuckActions([]), []);
  });

  await t.test('the movie or series comes with each download', () => {
    const poster = '/api/discover/images?p=tmdb%2Fw342%2Fa.jpg&s=x&e=1&g=y';
    const parsed = a.parseStuckDownloads(view({items: [item({name: 'Reacher', detail: 'S04E08', poster_url: poster})], removals: [removal({name: 'Weapons', detail: '2025'})]}));
    assert.deepEqual(parsed.items[0], {title: 'Some.Release.1080p', strikes: 2, failed_import: false, note: '', first_seen_at: '2026-12-10T09:00:00Z', checked_at: '2026-12-10T10:00:00Z', name: 'Reacher', detail: 'S04E08', poster_url: poster});
    assert.equal(parsed.removals[0].poster_url, null);
    for (const bad of [item({poster_url: 'https://evil.example/a.jpg'}), item({name: 'x'.repeat(301)}), item({detail: 'x'.repeat(21)}), item({name: undefined})])
      assert.throws(() => a.parseStuckDownloads(view({items: [bad]})));
  });

  await t.test('shown names fall back to the release name', () => {
    assert.deepEqual(a.stuckShownTitle(item({name: 'Reacher', detail: 'S04E08'})), {name: 'Reacher', detail: 'S04E08'});
    assert.deepEqual(a.stuckShownTitle(item({title: 'Weapons.2025.1080p.WEB-DL'})), {name: 'Weapons', detail: '2025'});
  });

  await t.test('the sidebar counts every download that needs attention', () => {
    const one = a.parseStuckDownloads(view({items: [item(), item({failed_import: true, strikes: 0})]}));
    const two = a.parseStuckDownloads(view({app_id: 4, items: [item()]}));
    assert.equal(a.stuckAttentionCount([one, two]), 3);
    assert.equal(a.stuckAttentionCount([]), 0);
  });
});

test('the Stuck downloads tab saves with the unsaved-changes bar and keeps Check now in its card', async () => {
  const {readFileSync, existsSync} = await import('node:fs');
  const src = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
  const form = src('components/arrApps/StuckDownloadsForm.tsx');
  const page = src('pages/AdminSettingsArrAppPage.tsx');
  assert.match(form, /<UnsavedChangesBar /);
  assert.match(form, /stuckEdited\(/);
  assert.match(form, /<CardActions>[\s\S]*Check now[\s\S]*<\/CardActions>/);
  assert.match(form, /checkStuckNow\(/);
  assert.match(form, /startsRemoving\(/);
  assert.match(form, /confirmLabel="Start removing"/);
  assert.doesNotMatch(form, /ResponsiveDialog/);
  assert.match(page, /<StuckDownloadsForm /);
  assert.doesNotMatch(page, /StuckDownloadsDialog/);
  assert.equal(existsSync(new URL('../frontend/src/components/discover/StuckDownloadsDialog.tsx', import.meta.url)), false);
});
