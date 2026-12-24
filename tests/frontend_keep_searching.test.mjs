import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/keepSearching';");
const settings = (extra = {}) => ({enabled: true, missing_enabled: true, batch_size: 2, sleep_interval_mins: 30, hourly_cap: 4, cooldown_days: 14,
  post_release_grace_hrs: 6, missing_hot_retry_window_hrs: 0, missing_hot_retry_interval_hrs: 2, queue_limit: 0, allowed_time_window: '', search_order: 'random',
  tag_filter_include: [], tag_filter_exclude: [9], tag_filter_missing_exclude: [], sonarr_search_mode: 'episode',
  cutoff_enabled: false, cutoff_batch_size: 1, cutoff_cooldown_days: 21, cutoff_hourly_cap: 1, tag_filter_cutoff_exclude: [],
  upgrade_enabled: false, upgrade_batch_size: 1, upgrade_cooldown_days: 90, upgrade_hourly_cap: 1, tag_filter_upgrade_exclude: [],
  upgrade_sonarr_search_mode: 'episode', upgrade_series_window_size: 5, lidarr_search_mode: 'album', upgrade_lidarr_search_mode: 'album', ...extra});
const run = (extra = {}) => ({started_at: '2026-12-06T10:00:00.123456789Z', finished_at: '2026-12-06T10:00:01.5Z', missing_searched: 1, upgrades_searched: 1, code: 'searched', message: '', titles: ['Wanted A', 'Upgrade me (cutoff)'], ...extra});
const view = (extra = {}) => ({...settings(), app_id: 3, revision: 2, state: 'scheduled', next_run_at: '2026-12-06T10:15:00.000000000Z', last_finished_at: '2026-12-06T10:00:01.5Z', searches_24h: 2, searches_1h: {missing: 1, cutoff: 1, upgrade: 0}, runs: [run()], ...extra});

test('Keep searching adapters', async t => {
  const a = await load();

  await t.test('views are strict and copy only known fields', () => {
    assert.deepEqual(a.parseKeepSearching({...view(), extra: 1, runs: [{...run(), secret: 'x'}]}), view());
    assert.equal(a.parseKeepSearching(view({revision: 0, enabled: false, state: 'off', next_run_at: null, runs: []})).revision, 0);
    assert.equal(a.parseKeepSearching(view({runs: [run({missing_searched: 250})]})).runs[0].missing_searched, 250);
    for (const bad of [view({state: 'waiting'}), view({hourly_cap: -1}), view({sleep_interval_mins: 0}), view({queue_limit: -1}), view({tag_filter_exclude: [9, 9]}),
      view({sonarr_search_mode: 'show'}), view({lidarr_search_mode: 'episode'}), view({upgrade_lidarr_search_mode: 'artist'}), view({search_order: 'newest'}), view({batch_size: 251}), view({upgrade_series_window_size: 0}),
      view({tag_filter_include: Array.from({length: 33}, (_, i) => i + 1)}), view({next_run_at: 'soon'}), view({runs: [run({code: 'odd'})]}),
      view({runs: [run({titles: ['x'.repeat(301)]})]}), view({app_id: 0}), view({searches_1h: {missing: -1, cutoff: 0, upgrade: 0}}), view({searches_1h: undefined}), view({missing_per_run: 1, batch_size: undefined})])
      assert.throws(() => a.parseKeepSearching(bad));
    assert.throws(() => a.parseKeepSearchingList({apps: [view(), view()]}));
    assert.equal(a.parseKeepSearchingList({apps: [view(), view({app_id: 4})]}).length, 2);
  });

  await t.test('the defaults are the settings table', () => {
    assert.deepEqual(a.KEEP_SEARCHING_DEFAULTS, settings({enabled: false, tag_filter_exclude: []}));
  });

  await t.test('values are checked before saving', () => {
    assert.equal(a.keepSearchingProblem(settings()), null);
    assert.match(a.keepSearchingProblem(settings({hourly_cap: Number.NaN})), /outside/);
    assert.match(a.keepSearchingProblem(settings({missing_enabled: false})), /at least one/);
    assert.equal(a.keepSearchingProblem(settings({missing_enabled: false, upgrade_enabled: true})), null);
    assert.equal(a.keepSearchingProblem(settings({enabled: false, missing_enabled: false})), null);
    // Upgrade values beyond what's used are saved and held to the limits.
    assert.equal(a.keepSearchingProblem(settings({upgrade_batch_size: 200, upgrade_cooldown_days: 0})), null);

    // The search window uses HH:MM-HH:MM ranges, like the server.
    for (const ok of ['', '  ', '22:00-06:00', '09:00-12:00, 18:00-22:00'])
      assert.equal(a.keepSearchingProblem(settings({allowed_time_window: ok})), null, ok);
    for (const [bad, message] of [['22:00', /HH:MM-HH:MM/], ['9:00-10:00', /HH:MM-HH:MM/], ['25:00-01:00', /Hours 00-23/], ['10:00-10:00', /start equals end/],
      ['10:00-11:00,', /Empty time range/], [Array(17).fill('01:00-02:00').join(','), /200 characters/]])
      assert.match(a.keepSearchingProblem(settings({allowed_time_window: bad})), message, bad);
    assert.match(a.allowedWindowProblem(Array(25).fill('1:0-2:0').join(',')), /at most 24/);
  });

  await t.test('the hourly budget shows each search that is on and capped', () => {
    const v = a.parseKeepSearching(view({cutoff_enabled: true, cutoff_hourly_cap: 3, upgrade_enabled: true, upgrade_hourly_cap: 0, searches_1h: {missing: 4, cutoff: 1, upgrade: 2}}));
    assert.deepEqual(a.keepSearchingBudgets(v), [
      {pass: 'missing', label: 'Missing', used: 4, cap: 4},
      {pass: 'cutoff', label: 'Cutoff', used: 1, cap: 3},
    ]);
    assert.deepEqual(a.keepSearchingBudgets(a.parseKeepSearching(view({missing_enabled: false, upgrade_enabled: true, upgrade_hourly_cap: 9}))), [
      {pass: 'upgrade', label: 'Upgrade', used: 0, cap: 5},
    ]);
    assert.deepEqual(a.keepSearchingBudgets(a.parseKeepSearching(view({enabled: false}))), []);
  });

  await t.test('a run outside the search window has its own outcome', () => {
    assert.equal(a.parseKeepSearching(view({runs: [run({code: 'outside_window'})]})).runs[0].code, 'outside_window');
    assert.equal(a.RUN_OUTCOMES.outside_window, 'Outside the search window');
  });

  await t.test('the tab counts only edited values as unsaved', () => {
    const saved = a.parseKeepSearching(view());
    assert.equal(a.keepSearchingEdited(saved, a.keepSearchingValues(saved)), false);
    assert.equal(a.keepSearchingEdited({...saved, revision: 0}, a.keepSearchingValues(saved)), false);
    assert.equal(a.keepSearchingEdited(saved, {...a.keepSearchingValues(saved), hourly_cap: 5}), true);
    assert.equal(a.keepSearchingEdited(saved, {...a.keepSearchingValues(saved), tag_filter_exclude: []}), true);
  });

  await t.test('summaries name what each run searches', () => {
    assert.equal(a.describeKeepSearching('radarr', settings({cutoff_enabled: true})), '2 missing movies and 1 below cutoff every 30 minutes');
    assert.equal(a.describeKeepSearching('sonarr', settings({sleep_interval_mins: 120})), '2 missing episodes every 2 hours');
    assert.equal(a.describeKeepSearching('sonarr', settings({sonarr_search_mode: 'season_context', batch_size: 1})), '1 missing season every 30 minutes');
    assert.equal(a.describeKeepSearching('lidarr', settings()), '2 missing albums every 30 minutes');
    assert.equal(a.describeKeepSearching('lidarr', settings({lidarr_search_mode: 'artist_context'})), '2 missing artists every 30 minutes');
    assert.equal(a.describeKeepSearching('radarr', settings({missing_enabled: false, upgrade_enabled: true, upgrade_batch_size: 3, sleep_interval_mins: 1440})), '3 upgrades every day');
  });
});

test('the Keep searching tab is one settings form with the settings table labels', async () => {
  const {readFileSync, existsSync} = await import('node:fs');
  const src = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
  const form = src('components/arrApps/KeepSearchingForm.tsx');
  for (const label of ['Enable missing search', 'Batch Size', 'Sleep \\(minutes\\)', 'Hourly Cap', 'Cooldown \\(days\\)', 'Post-Release Grace \\(hrs\\)', 'Hot Retry Window \\(hrs\\)',
    'Hot Retry Interval \\(hrs\\)', 'Sonarr missing search mode', 'Missing Tag Exclude', 'Enable cutoff search', 'Cutoff Batch', 'Cutoff Cooldown', 'Cutoff Cap', 'Cutoff Tag Exclude',
    'Enable upgrade search', 'Upgrade Batch', 'Upgrade Cooldown \\(days\\)', 'Upgrade Hourly Cap', 'Sonarr upgrade search mode', 'Lidarr missing search mode', 'Lidarr upgrade search mode', 'Upgrade Series Window \\(per cycle\\)', 'Upgrade Tag Exclude',
    'Queue Limit', 'Allowed Search Window', 'Search Order', 'Tag Filter · Include', 'Tag Filter · Exclude'])
    assert.match(form, new RegExp(label), label);
  // The choices' labels sit with the values the settings are checked against.
  const lib = src('lib/keepSearching.ts');
  for (const label of ['Episode search \\(default\\)', 'Season-context search \\(advanced\\)', 'Album search \\(default\\)', 'Artist-context search \\(advanced\\)', 'Random \\(default\\)', 'Chronological'])
    assert.match(lib, new RegExp(label), label);
  assert.match(form, /SEARCH_MODES/);
  assert.match(form, /SEARCH_ORDERS/);
  assert.match(form, /<UnsavedChangesBar /);
  // Each section explains its settings in an (i) dialog.
  for (const title of ['Missing search', 'Cutoff search', 'Upgrade search', 'Schedule & filters'])
    assert.match(form, new RegExp(`title: '${title}'`), title);
  assert.match(form, /<InfoButton title=\{info\.title\}>/);
  const activity = src('pages/ArrAppPage.tsx') + src('components/arrApps/ArrAppParts.tsx');
  assert.match(activity, /keepSearchingBudgets\(/);
  assert.match(activity, /<Progress /);
  assert.match(form, /keepSearchingEdited\(/);
  assert.match(form, /<CardActions>[\s\S]*Run now[\s\S]*<\/CardActions>/);
  assert.doesNotMatch(form, /ResponsiveDialog/);
  // Each type of app shows only its own settings.
  assert.match(form, /app\.kind === 'sonarr' \?/);
  assert.match(form, /app\.kind === 'lidarr' \?/);
  assert.match(src('pages/AdminSettingsArrAppPage.tsx'), /<KeepSearchingForm /);
  assert.equal(existsSync(new URL('../frontend/src/components/discover/KeepSearchingDialog.tsx', import.meta.url)), false);
});
