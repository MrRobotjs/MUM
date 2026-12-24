import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/arrAppsOverview';");
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const NOW = Date.parse('2026-12-22T12:00:00Z');
const ago = minutes => new Date(NOW - minutes * 60_000).toISOString();

const app = (extra = {}) => ({app_id: 1, name: 'Radarr', type: 'radarr', is_4k: false, enabled: true, app_enabled: true, wanted: 25, eligible: 17, library: {tracked: 25, eligible: 17, gated: 4, unreleased: 4, missing_cooldown: 2, cutoff_cooldown: 1, upgrade_cooldown: 1}, searched: 6,
  cooldown_total: 4, cooldown_next: [{title: 'Movie', pass: 'missing', ready_at: '2026-12-22T14:00:00.000000000Z'}], hourly_used: 1, hourly_cap: 6,
  chips: {sleep_interval_mins: 30, batch_size: 2, hourly_cap: 4, cooldown_days: 14, post_release_grace_hrs: 6, upgrade_cooldown_days: 90, cutoff_enabled: true},
  last_search_at: ago(14), next_run_at: new Date(NOW + 16 * 60_000).toISOString(), running: false, ...extra});
const overview = (extra = {}) => ({checked_at: ago(0), apps_on: 2, apps_total: 2, last_search_at: ago(14),
  library: {tracked: 25, eligible: 17, gated: 4, unreleased: 4, missing_cooldown: 2, cutoff_cooldown: 1, upgrade_cooldown: 1},
  recent: [{title: 'Movie', pass: 'request', app_id: 1, app_name: 'Radarr', app_type: 'radarr', is_4k: false, searched_at: ago(14)}],
  apps: [app(), app({app_id: 2, name: 'Sonarr', type: 'sonarr'})], ...extra});

test('Arr Apps overview adapters', async t => {
  const a = await load();

  await t.test('the overview is checked and copied', () => {
    assert.deepEqual(a.parseOverview({...overview(), extra: 1}), overview());
    for (const bad of [overview({apps_on: -1}), overview({library: undefined}), overview({recent: [{title: 'x', pass: 'hunt'}]}),
      overview({apps: [app({type: 'lidarr'})]}), overview({apps: [app({wanted: -2})]}), overview({apps: [app({cooldown_next: [{title: 'x', pass: 'missing', ready_at: 'soon'}]})]}),
      overview({library: {...overview().library, tracked: 99}}), overview({last_search_at: 'yesterday'})])
      assert.throws(() => a.parseOverview(bad));
    assert.equal(a.parseOverview(overview({apps_on: 1, apps_total: 1, apps: [app({wanted: null, eligible: null, library: null, last_search_at: null})]})).apps[0].library, null);
    assert.throws(() => a.parseOverview(overview({apps_on: 1, apps_total: 1, apps: [app({library: null})]})));
  });

  await t.test('the headline says how many apps are searching', () => {
    assert.equal(a.overviewHeadline(a.parseOverview(overview()), NOW), 'All 2 apps searching. Last search 14m ago.');
    assert.equal(a.overviewHeadline(a.parseOverview(overview({apps_on: 1})), NOW), '1 of 2 apps searching. Last search 14m ago.');
    assert.equal(a.overviewHeadline(a.parseOverview(overview({apps_on: 0, last_search_at: null})), NOW), 'Keep searching is off on every app.');
    assert.equal(a.overviewHeadline(a.parseOverview(overview({apps_on: 1, apps_total: 1, apps: [app()], last_search_at: null})), NOW), 'All 1 app searching.');
    assert.equal(a.overviewHeadline(a.parseOverview(overview({apps_on: 0, apps_total: 0, apps: [], last_search_at: null})), NOW), 'No Arr apps yet.');
  });

  await t.test('cards show a dash before the first run, the chips and the footer', () => {
    assert.equal(a.overviewCount(null), '–');
    assert.equal(a.overviewCount(1234), '1,234');
    const chips = c => a.overviewChips(c).map(({label, value}) => `${label} ${value}`);
    assert.deepEqual(chips(app().chips), ['Every 30m', 'Batch 2', 'Cap/h 4', 'Cooldown 14d', 'Grace 6h', 'Upgrade 90d', 'Cutoff on']);
    assert.deepEqual(chips({...app().chips, sleep_interval_mins: 120, hourly_cap: 0, upgrade_cooldown_days: null, cutoff_enabled: false}),
      ['Every 2h', 'Batch 2', 'Cap/h none', 'Cooldown 14d', 'Grace 6h']);
    assert.deepEqual(a.overviewChips(app().chips).filter(c => c.on).map(c => c.label), ['Upgrade', 'Cutoff'], 'searches that are on stand out');
    assert.deepEqual(a.overviewFooter(app(), NOW), {next: 'Next run in 16m 0s', last: 'Last search 14m ago'});
    assert.equal(a.overviewFooter(app({running: true}), NOW).next, 'Searching now');
    assert.deepEqual(a.overviewFooter(app({enabled: false, next_run_at: null}), NOW), {next: 'Off', last: 'Last search 14m ago'});
    assert.deepEqual(a.overviewFooter(app({app_enabled: false, next_run_at: null, last_search_at: null}), NOW), {next: 'Paused while the app is off', last: 'No recent search'});
    assert.equal(a.overviewBudget(app()), '1 / 6');
    assert.equal(a.overviewBudget(app({hourly_cap: 0, hourly_used: 3})), '3 this hour, no cap');
  });

  await t.test('cooldown times read in days and hours down to minutes', () => {
    assert.equal(a.cooldownSpan(((11 * 24 + 4) * 60 + 20) * 60_000), '11d 4h');
    assert.equal(a.cooldownSpan(9 * 24 * 60 * 60_000), '9d');
    assert.equal(a.cooldownSpan((5 * 60 + 12) * 60_000), '5h 12m');
    assert.equal(a.cooldownSpan(42 * 60_000), '42m');
    assert.equal(a.cooldownSpan(-5), '0m');
  });
});

test('the overview page is the first link in the Arr Apps group', async () => {
  const {generateBreadcrumbs: b} = await loadFrontend("export * from './src/components/layout/breadcrumbs';");
  assert.deepEqual(b('/admin/arr-apps'), [{label: 'Arr Apps', href: '/admin/arr-apps'}]);
  assert.deepEqual(b('/admin/arr-apps/radarr').map(c => c.label), ['Arr Apps', 'Radarr']);
  assert.deepEqual(b('/admin/arr-apps/sonarr++/stuck-downloads').map(c => c.label), ['Arr Apps', 'Sonarr++', 'Stuck downloads']);
  assert.deepEqual(b('/admin/arr-apps/radarr/keep-searching').at(-1), {label: 'Keep searching', href: '/admin/arr-apps/radarr/keep-searching'});
  assert.match(source('components/layout/NavArrApps.tsx'), /appLinks\.arrAppsOverview\(\)[\s\S]*<ArrAppNavItem/);
  assert.match(source('router/AppRouter.tsx'), /path: 'arr-apps', component: ArrAppsOverviewPage/);
  assert.match(source('router/appLinks.ts'), /arrAppsOverview/);
  const page = source('pages/ArrAppsOverviewPage.tsx');
  for (const part of ['Library health', 'Recent searches', 'Add app'])
    assert.match(page + source('components/arrApps/ArrAppsLibraryHealth.tsx'), new RegExp(part), part);
  // A plain page header: no line above the title and no icon.
  assert.doesNotMatch(page, /KEEP SEARCHING|faGaugeHigh/);
  assert.match(page, /<PageHeader title="Overview" description=\{overviewHeadline\(overview, now\)\} \/>/);
  const card = source('components/arrApps/ArrAppOverviewCard.tsx');
  for (const part of ['Wanted', 'Eligible', 'Searched \\(24h\\)', 'Cooldown schedule', 'in cooldown', 'Hourly budget', 'Run now'])
    assert.match(card, new RegExp(part), part);
  assert.match(card, /cooldownSpan\(/, 'cooldown times in days and hours');
  assert.doesNotMatch(card, /border-t-4|\.accent\b/, 'no coloured top border on the app cards');
  assert.doesNotMatch(page, /md:grid-cols-2">\s*<ArrAppsLibraryHealth/, 'library health spans the page, not half of it');
  assert.match(source('components/arrApps/ArrAppsLibraryHealth.tsx'), /\{library\[p\.key\]\} \{p\.label\}/, 'the legend gives each part its count');
  // The page is MUM's own wording.
  for (const file of ['pages/ArrAppsOverviewPage.tsx', 'components/arrApps/ArrAppsLibraryHealth.tsx', 'components/arrApps/ArrAppOverviewCard.tsx', 'lib/arrAppsOverview.ts'])
    assert.doesNotMatch(source(file), /hound|patrol|dispatch|hunt|\binstances?\b/i, file);
  // One icon per search, shared with the search history.
  assert.match(source('lib/keepSearching.ts'), /export const PASS_ICONS/);
  assert.match(source('pages/ArrAppKeepSearchingPage.tsx'), /PASS_ICONS/);
  assert.match(card + source('pages/ArrAppsOverviewPage.tsx'), /PASS_ICONS/);
});

test('the overview colours what the eye should find first', () => {
  const tints = source('lib/keepSearching.ts');
  for (const pass of ['missing', 'cutoff', 'upgrade', 'request'])
    assert.match(tints, new RegExp(`export const PASS_TINTS[\\s\\S]*${pass}: 'text-\\w+-600 dark:text-\\w+-400'`), pass);
  const card = source('components/arrApps/ArrAppOverviewCard.tsx');
  const page = source('pages/ArrAppsOverviewPage.tsx');
  const activity = source('pages/ArrAppKeepSearchingPage.tsx');
  for (const [name, file] of [['card', card], ['page', page], ['activity', activity], ['help', source('components/arrApps/ArrAppHelp.tsx')]])
    assert.match(file, /PASS_TINTS\[/, `${name}: search icons carry their colour`);
  assert.match(card, /ARR_LOOK\[app\.type\]\.text/, 'the app type, cooldown times and Run now take the app colour');
  assert.match(page, /ARR_LOOK\[r\.app_type\]\.text/, 'recent searches name the app in its colour');
  assert.match(card + source('components/arrApps/ArrAppsLibraryHealth.tsx'), /ELIGIBLE_TEXT/, 'eligible counts are green');
  const health = source('components/arrApps/ArrAppsLibraryHealth.tsx');
  assert.match(health, /PART_COLOURS[\s\S]*missing_cooldown: 'bg-sky-500'[\s\S]*cutoff_cooldown: 'bg-amber-500'[\s\S]*upgrade_cooldown: 'bg-violet-500'/, 'the bar uses the search colours');
});

test('the countdown to the next run is live to the second', async () => {
  const k = await loadFrontend("export * from './src/lib/keepSearching'");
  const now = Date.parse('2026-12-24T10:00:00Z');
  assert.equal(k.nextRunText('2026-12-24T10:05:20Z', now), 'Next run in 5m 20s');
  assert.equal(k.nextRunText('2026-12-24T11:00:09Z', now, 'check'), 'Next check in 1h 0m 9s');
  assert.equal(k.nextRunText('2026-12-24T09:59:59Z', now), 'Due now');
  assert.equal(k.nextRunText(null, now), 'Scheduled');
});
