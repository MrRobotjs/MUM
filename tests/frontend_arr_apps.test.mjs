import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Arr Apps: each app opens into its own pages in the sidebar: Overview, Keep
// searching and Stuck downloads. Addresses use the app's name, or ~id when two
// apps share a name.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const app = (id, name, kind = 'sonarr') => ({id, name, kind});

test('arr app addresses use the name, or the id when names clash', async () => {
  const m = await loadFrontend("export {arrAppSlug, findArrApp} from './src/lib/arrApps';");
  const apps = [app(1, 'Radarr++', 'radarr'), app(2, 'Sonarr++'), app(3, 'Sonarr 4K'), app(4, 'Sonarr 4K')];
  assert.equal(m.arrAppSlug(apps, apps[0]), 'radarr++');
  assert.equal(m.arrAppSlug(apps, apps[1]), 'sonarr++');
  assert.equal(m.arrAppSlug(apps, apps[2]), '~3');
  assert.equal(m.arrAppSlug(apps, apps[3]), '~4');
  assert.equal(m.findArrApp(apps, 'sonarr++')?.id, 2);
  assert.equal(m.findArrApp(apps, '~4')?.id, 4);
  assert.equal(m.findArrApp(apps, 'sonarr-4k'), undefined, 'a shared name opens neither');
  assert.equal(m.findArrApp(apps, '~2'), undefined, 'an app with its own name is not opened by id');
  assert.equal(m.findArrApp(apps, 'lidarr'), undefined);
});

test('the sidebar opens each Arr app into its pages, for people who can see the Arr apps', () => {
  const sidebar = source('components/layout/AppSidebar.tsx');
  assert.doesNotMatch(sidebar, /title: 'Downloads'|\/admin\/downloads/);
  assert.match(sidebar, /const \{ apps: arrApps \} = useArrApps\(hasPermission\('view_arr_apps'\)\)/);
  assert.match(sidebar, /\{!isFocusedRoute && arrApps\.length > 0 \? <NavArrApps apps=\{arrApps\} \/>/);
  assert.doesNotMatch(sidebar, /useStuckDownloads/, 'the sidebar reads counts, not every download');
  const nav = source('components/layout/NavArrApps.tsx');
  assert.match(nav, /title: "Overview"[\s\S]*title: "Keep searching"[\s\S]*title: "Stuck downloads"/);
  assert.match(nav, /useArrAppSummaries\(\)/);
  assert.match(nav, /attentionCount\(stuck\)/);
  assert.match(nav, /<ArrAppNavItem key=\{app\.id\}/, 'apps may share a name');
  assert.match(nav, /aria-label=\{`Show \$\{app\.name\} pages`\}/);
});

test('each arr app has an overview, a Keep searching page and a Stuck downloads page', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'arr-apps\/\$appId', component: ArrAppPage/);
  assert.match(router, /path: 'arr-apps\/\$appId\/keep-searching', component: ArrAppKeepSearchingPage/);
  assert.match(router, /path: 'arr-apps\/\$appId\/stuck-downloads', component: ArrAppStuckDownloadsPage/);
  assert.doesNotMatch(router, /path: 'downloads'|path: 'admin\/requests'/, 'old addresses are not forwarded');
  assert.match(source('components/arrApps/ArrAppFrame.tsx'), /if \(!canView\) return <Navigate to=\{HOME_PATH\} replace \/>/);
  for (const page of ['ArrAppPage', 'ArrAppKeepSearchingPage', 'ArrAppStuckDownloadsPage'])
    assert.match(source(`pages/${page}.tsx`), /<ArrAppFrame>/, page);
});

test('each tab of an Arr app settings page asks for its own permission', async () => {
  const m = await loadFrontend("export * from './src/lib/arrAppSettings'");
  const tabs = (...held) => m.arrAppSettingsTabs((p) => held.includes(p));
  assert.deepEqual(tabs('edit_arr_apps'), ['connection']);
  assert.deepEqual(tabs('keep_searching', 'stuck_downloads'), ['keep-searching', 'stuck-downloads']);
  assert.deepEqual(tabs('view_arr_apps', 'remove_arr_apps'), []);
  const page = source('pages/AdminSettingsArrAppPage.tsx');
  assert.match(page, /hasPermission\('remove_arr_apps'\) && <Button/);
  assert.match(source('components/arrApps/ArrAppParts.tsx'), /job === 'search' \? 'keep_searching' : 'stuck_downloads'/);
});

test('the page header shows the app, its health and version, with Help and settings', () => {
  const page = source('pages/ArrAppPage.tsx');
  assert.match(page, /icon=\{<ArrMark kind=\{app\.kind\} className="size-9" \/>\}/);
  assert.match(page, /<ArrAppHelp app=\{app\} \/>/);
  assert.doesNotMatch(page, /InfoButton|info=\{/, 'Help replaces the (i) beside the name');
  assert.doesNotMatch(page, />Open \{ARR_APPS/, 'Help takes the place of the Open button');
  assert.match(source('components/arrApps/ArrAppParts.tsx'), /aria-label=\{`\$\{app\.name\} settings`\}/);
  assert.match(page, /description=\{<ArrAppStatusLine app=\{app\} \/>\}/);
  assert.match(source('components/arrApps/ArrAppStatusLine.tsx'), /app\.version \? <>/);
  assert.match(source('components/common/PageHeader.tsx'), /icon\?: ReactNode/);
});

test('Help explains every part of the pages', () => {
  const help = source('components/arrApps/ArrAppHelp.tsx');
  for (const part of ['Stuck downloads', 'Keep searching', 'Needs attention', 'Library health', 'Cooldown', 'Search history', 'All runs', 'Listed only', 'Dry run', 'Import failed'])
    assert.ok(help.includes(part), part);
  assert.match(help, /STUCK_OUTCOME_NOTES/, 'removal outcomes are explained from the same wording as the details');
  assert.match(help, /RUN_OUTCOMES/);
});

test('Help names the icon each searched title carries and points to the Overview', () => {
  const help = source('components/arrApps/ArrAppHelp.tsx');
  assert.match(help, /PASS_NOTES: Record<SearchedFrom, string>/, 'one note per search a title can come from');
  assert.match(help, /<FontAwesomeIcon icon=\{PASS_ICONS\[pass\]\}/, 'the same icons as the run rows');
  assert.match(help, /PASS_NAMES\[pass\]/);
  assert.match(help, /appLinks\.arrAppsOverview\(\)/, 'links to the Arr Apps Overview');
});

test('arr health reads as connected, unreachable, off or not checked', async () => {
  const m = await loadFrontend("export {ARR_HEALTH} from './src/lib/arrApps';");
  assert.deepEqual(Object.fromEntries(Object.entries(m.ARR_HEALTH).map(([k, v]) => [k, v.label])),
    {online: 'Connected', offline: 'Unreachable', disabled: 'Turned off', unchecked: 'Not checked yet'});
});

test('radarr sits sits on a grey disc in the dark theme only, so its dark outline shows', () => {
  const look = source('components/arrApps/ArrMark.tsx');
  assert.match(look, /rounded-full dark:bg-zinc-400/);
  assert.doesNotMatch(look, /bg-\[#ececec\]/, 'no white disc');
  assert.match(look, /className="size-full object-contain dark:size-3\/4"/, 'full size in the light theme');
  assert.match(look, /radarr: \{ image: '\/images\/arr\/radarr\.png', tint: '[^']+', text: 'text-amber-700 dark:text-amber-400', fill: 'bg-amber-700 text-white', disc: true \}/);
  assert.match(look, /lidarr: \{ image: '\/images\/arr\/lidarr\.png'/);
  assert.match(look, /sonarr: \{ image: '\/images\/arr\/sonarr\.png', tint: '[^']+', text: 'text-sky-700 dark:text-sky-400', fill: 'bg-sky-700 text-white', disc: false \}/);
  assert.match(look, /export const ArrMark = /);
  assert.match(look, /<SettingIcon className=\{ARR_LOOK\[kind\]\.tint\}><ArrMark kind=\{kind\} className="size-6" \/><\/SettingIcon>/);
  assert.match(source('components/layout/NavArrApps.tsx'), /<ArrMark kind=\{app\.kind\} className="size-4" \/>/);
});

test('rows are grouped by day, newest day first, keeping their order', async () => {
  const m = await loadFrontend("export {groupByDay} from './src/lib/arrAppHistory';");
  const at = (occurred_at, title) => ({occurred_at, title});
  const day = (item) => item.occurred_at.slice(0, 10);
  const groups = m.groupByDay([at('2026-12-14T10:00:00Z', 'a'), at('2026-12-14T09:00:00Z', 'b'), at('2026-12-13T22:00:00Z', 'c')], day);
  assert.deepEqual(groups.map((g) => [g.day, g.items.map((i) => i.title)]), [['2026-12-14', ['a', 'b']], ['2026-12-13', ['c']]]);
  assert.deepEqual(m.groupByDay([], day), []);
});

test('the lists on an app\'s pages are checked and copied', async () => {
  const m = await loadFrontend("export * from './src/lib/arrAppHistory';");
  const pagination = {page: 1, page_size: 20, total_items: 21, total_pages: 2};
  const searched = {title: 'A', pass: 'request', searched_at: '2026-12-24T10:00:00Z'};
  assert.deepEqual(m.parseHistoryPage({items: [{...searched, extra: 1}], pagination}, m.parseSearchedTitle), {items: [searched], total: 21, hasMore: true});
  assert.equal(m.parseHistoryPage({items: [], pagination: {...pagination, page: 2}}, m.parseSearchedTitle).hasMore, false);
  const cooldown = {title: 'A', pass: 'missing', searched_at: '2026-12-24T10:00:00Z', ready_at: '2026-12-27T10:00:00Z'};
  assert.deepEqual(m.parseCooldownTitle(cooldown), cooldown);
  assert.throws(() => m.parseCooldownTitle({...cooldown, pass: 'request'}));
  assert.throws(() => m.parseSearchedTitle({...searched, searched_at: 'soon'}));
  assert.throws(() => m.parseHistoryPage({items: []}, m.parseSearchedTitle));
  assert.throws(() => m.parseSearchRuns({runs: [{code: 'x'}]}));
  assert.deepEqual(m.parseStuckChecks({runs: []}), []);
});

test('downloads of one title share a row, the closest to removal first', async () => {
  const m = await loadFrontend("export {groupAttention, splitEpisode, latestActivity, searchEntries} from './src/lib/arrAppHistory';");
  const item = (name, detail, strikes, failed_import = false) => ({title: 'x', name, detail, strikes, failed_import, note: '', poster_url: null});
  const groups = m.groupAttention([item('Mobland', 'S02E09', 0, true), item('Silo', 'S03E08', 1), item('South Park', 'S29E02', 2), item('South Park', 'S29E04', 1), item('South Park', 'S29E06', 0, true)]);
  assert.deepEqual(groups.map((g) => [g.name, g.items.map((i) => i.detail)]), [['South Park', ['S29E02', 'S29E04']], ['Silo', ['S03E08']], ['Mobland', ['S02E09']], ['South Park', ['S29E06']]]);
  assert.deepEqual(m.splitEpisode('The Cleaning Lady (US) S04'), {name: 'The Cleaning Lady (US)', detail: 'S04'});
  assert.deepEqual(m.splitEpisode('Lopez vs Lopez S03E02'), {name: 'Lopez vs Lopez', detail: 'S03E02'});
  assert.deepEqual(m.splitEpisode('Jung Kook - GOLDEN'), {name: 'Jung Kook - GOLDEN', detail: ''});
  const s = (title, hour) => ({title, pass: 'missing', searched_at: `2026-12-24T${hour}:00:00Z`});
  const latest = m.latestActivity([s('b', '10'), s('d', '08')], [{title: 'a', occurred_at: '2026-12-24T11:00:00Z'}, {title: 'c', occurred_at: '2026-12-24T09:00:00Z'}], 3);
  assert.deepEqual(latest.map((e) => (e.searched ?? e.removed).title), ['a', 'b', 'c']);
  const run = (code, hour) => ({code, finished_at: `2026-12-24T${hour}:00:00Z`, titles: []});
  const runs = [run('failed', '09'), run('nothing_to_search', '09'), run('failed', '05')];
  assert.equal(m.searchEntries([s('b', '10'), s('d', '08')], runs, true).length, 3, 'an older failure waits for Show more');
  assert.equal(m.searchEntries([s('b', '10'), s('d', '08')], runs, false).length, 4);
});

test('rows say why in words', async () => {
  const m = await loadFrontend("export {attentionReason, removalReason, stuckFacts, stuckFigures, attentionCount} from './src/lib/stuckDownloads';export {keepSearchingFacts, KEEP_SEARCHING_DEFAULTS} from './src/lib/keepSearching';");
  const settings = {enabled: true, dry_run: false, strikes: 3, max_size_gb: 25, max_download_minutes: 120, search_again: true, remove_failed_imports: false, interval_minutes: 10};
  const item = (extra) => ({failed_import: false, note: '', strikes: 1, ...extra});
  assert.equal(m.attentionReason(item(), settings, 'Sonarr'), 'No progress at the last checks');
  assert.equal(m.attentionReason(item({strikes: 2, note: 'The download is stalled.'}), settings, 'Sonarr'), 'The download is stalled. One more check and it’s removed.');
  assert.equal(m.attentionReason(item({strikes: 2}), {...settings, dry_run: true}, 'Sonarr'), 'No progress at the last checks. One more check and it’s flagged.');
  assert.equal(m.attentionReason(item({failed_import: true, strikes: 0}), settings, 'Sonarr'), 'Sonarr didn’t give a reason');
  const removal = (extra) => ({reason: 'no_progress', outcome: 'removed', strikes: 3, note: '', ...extra});
  assert.equal(m.removalReason(removal()), 'No progress for 3 checks');
  assert.equal(m.removalReason(removal({outcome: 'would_remove', note: 'Stalled'})), 'Would remove. Stalled');
  assert.equal(m.removalReason(removal({reason: 'returned'})), 'Came back after it was removed');
  assert.deepEqual(m.stuckFacts(settings).map((f) => f.value), ['Every 10 minutes', '3 checks without progress', 'Searches for a new copy', 'Listed only']);
  assert.equal(m.stuckFacts({...settings, dry_run: true})[2].value, 'Nothing, this is a dry run');
  const found = {state: 'scheduled', last_finished_at: '2026-12-24T10:00:00Z', stuck: 9, failed_imports: 0, removed_30d: 14, would_remove_30d: 2};
  assert.deepEqual(m.stuckFigures(found, false).map((f) => `${f.label} ${f.value}`), ['Stuck 9', 'Failed imports 0', 'Removed (30d) 14']);
  assert.equal(m.stuckFigures(found, true)[2].value, '2');
  assert.deepEqual(m.stuckFigures({...found, last_finished_at: null}, false).map((f) => f.value), ['–', '–', '–']);
  assert.deepEqual(m.stuckFigures({...found, state: 'off'}, false).map((f) => f.value), ['–', '–', '–'], 'what it found before it was turned off is out of date');
  assert.equal(m.attentionCount({...found, failed_imports: 2}), 11);
  assert.equal(m.attentionCount({...found, state: 'off'}), 0);
  assert.equal(m.attentionCount(undefined), 0);
  const facts = (extra) => Object.fromEntries(m.keepSearchingFacts({...m.KEEP_SEARCHING_DEFAULTS, ...extra}).map((f) => [f.label, f.value]));
  assert.deepEqual(facts({}), {Runs: 'Every 30 minutes, 2 at a time', Cooldown: '14 days', 'After release': 'Waits 6 hours', 'Better quality': 'Not searched'});
  assert.deepEqual(facts({cutoff_enabled: true, upgrade_enabled: true, post_release_grace_hrs: 0, allowed_time_window: '01:00-07:00'}),
    {Runs: 'Every 30 minutes, 2 at a time', 'Only between': '01:00-07:00', Cooldown: '14 days, cutoff 21 days, upgrades 90 days', 'After release': 'No wait', 'Better quality': 'Cutoff and upgrades'});
});

test('the overview shows both jobs and only what needs attention', () => {
  const page = source('pages/ArrAppPage.tsx');
  for (const part of ['Wanted', 'Eligible', 'Searched (24h)', 'Nothing is searched.', 'Nothing is checked.', 'Latest activity', 'See all', 'Set up'])
    assert.ok(page.includes(part), part);
  assert.match(page, /if \(!view\?\.enabled \|\| !view\.items\.length\) return null/, 'no Needs attention when all is well or nothing is checked');
  const searching = source('pages/ArrAppKeepSearchingPage.tsx');
  for (const part of ['Library health', 'Hourly budget', 'Settings', 'Cooldown', 'Search history', 'All runs']) assert.ok(searching.includes(part), part);
  const stuck = source('pages/ArrAppStuckDownloadsPage.tsx');
  for (const part of ['Last check', 'Settings', 'Needs attention', 'Failed imports', 'Past checks', 'This is a dry run']) assert.ok(stuck.includes(part), part);
});

test('download rows open a details dialog', () => {
  const rows = source('components/arrApps/StuckDownloadRows.tsx');
  assert.match(rows, /<StrikePips /);
  assert.match(rows, /<button type="button" onClick=\{onOpen\}/);
  assert.match(rows, /<StuckDetails /);
  const details = source('components/arrApps/StuckDetails.tsx');
  assert.match(details, /stuckProgress\(/);
  assert.match(details, /STUCK_OUTCOME_NOTES\[/);
  assert.match(details, /font-mono/, 'the release name is shown as written');
  assert.match(details, /target="_blank" rel="noopener noreferrer"/);
  assert.match(details, /arrOpenURL\(app\)/);
});
