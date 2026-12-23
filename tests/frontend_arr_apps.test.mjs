import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Arr Apps: one sidebar link per Radarr or Sonarr app, each opening its own
// page of stuck downloads. Addresses use the app's name, or ~id when two apps
// share a name.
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

test('the sidebar lists Arr Apps for administrators instead of Downloads', () => {
  const sidebar = source('components/layout/AppSidebar.tsx');
  assert.doesNotMatch(sidebar, /title: 'Downloads'|\/admin\/downloads/);
  assert.match(sidebar, /const \{ apps: arrApps \} = useArrApps\(isAdministrator\)/);
  assert.match(sidebar, /const \{ stuck \} = useStuckDownloads\(isAdministrator && arrApps\.length > 0\)/);
  assert.match(sidebar, /<NavMain items=\{\[overviewItem, \.\.\.arrAppItems\]\} label="Arr Apps" \/>/);
  assert.match(sidebar, /isAdministrator && !isFocusedRoute && arrAppItems\.length > 0/);
  const nav = source('components/layout/NavMain.tsx');
  assert.match(nav, /<SidebarMenuItem key=\{item\.url\}>/, 'apps may share a name, so items are keyed by address');
  assert.match(nav, /\{item\.iconNode \?\? \(item\.icon && <FontAwesomeIcon icon=\{item\.icon\} className="h-4 w-4" \/>\)\}/);
});

test('each arr app has its own page', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'arr-apps\/\$appId', component: ArrAppPage/);
  assert.doesNotMatch(router, /path: 'downloads'|path: 'admin\/requests'/, 'old addresses are not forwarded');
  const page = source('pages/ArrAppPage.tsx');
  assert.match(page, /if \(!isAdministrator\) return <Navigate to=\{HOME_PATH\} replace \/>/);
  assert.match(page, /<ArrAppActivity app=\{app\} \/>/);
  const list = source('components/arrApps/ArrAppActivity.tsx');
  assert.doesNotMatch(list, /FilterButton|All servers/, 'one app per page, no server filter');
  assert.match(source('components/layout/breadcrumbs.ts'), /paths\[0\] === 'arr-apps'/);
});

test('the page header shows the app, its health and version, with Help and settings', () => {
  const page = source('pages/ArrAppPage.tsx');
  assert.match(page, /icon=\{<ArrMark kind=\{app\.kind\} className="size-9" \/>\}/);
  assert.match(page, /<ArrAppHelp app=\{app\} \/>/);
  assert.doesNotMatch(page, /InfoButton|info=\{/, 'Help replaces the (i) beside the name');
  assert.doesNotMatch(page, />Open \{ARR_APPS/, 'Help takes the place of the Open button');
  assert.match(page, /aria-label=\{`\$\{app\.name\} settings`\}/);
  assert.match(page, /description=\{<ArrAppStatusLine app=\{app\} \/>\}/);
  assert.match(source('components/arrApps/ArrAppStatusLine.tsx'), /app\.version \? <>/);
  assert.match(source('components/common/PageHeader.tsx'), /icon\?: ReactNode/);
});

test('Help explains every part of the page', () => {
  const help = source('components/arrApps/ArrAppHelp.tsx');
  for (const part of ['Stuck downloads', 'Keep searching', 'Needs attention', 'Removed lately', 'Searched lately', 'Listed only', 'Dry run', 'Import failed'])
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
  assert.match(look, /radarr: \{ image: '\/images\/arr\/radarr\.png', tint: '[^']+', text: 'text-amber-700 dark:text-amber-400', disc: true \}/);
  assert.match(look, /lidarr: \{ image: '\/images\/arr\/lidarr\.png'/);
  assert.match(look, /sonarr: \{ image: '\/images\/arr\/sonarr\.png', tint: '[^']+', text: 'text-sky-700 dark:text-sky-400', disc: false \}/);
  assert.match(look, /export const ArrMark = /);
  assert.match(look, /<SettingIcon className=\{ARR_LOOK\[kind\]\.tint\}><ArrMark kind=\{kind\} className="size-6" \/><\/SettingIcon>/);
  assert.match(source('components/layout/AppSidebar.tsx'), /iconNode: <ArrMark kind=\{app\.kind\} className="size-4" \/>/);
});

test('removals are grouped by day, newest day first, keeping their order', async () => {
  const m = await loadFrontend("export {groupByDay} from './src/lib/stuckDownloads';");
  const at = (occurred_at, title) => ({occurred_at, title});
  const day = (iso) => iso.slice(0, 10);
  const groups = m.groupByDay([at('2026-12-14T10:00:00Z', 'a'), at('2026-12-14T09:00:00Z', 'b'), at('2026-12-13T22:00:00Z', 'c')], day);
  assert.deepEqual(groups.map((g) => [g.day, g.items.map((i) => i.title)]), [['2026-12-14', ['a', 'b']], ['2026-12-13', ['c']]]);
  assert.deepEqual(m.groupByDay([], day), []);
});

test('searched lately lists each run with what it searched, newest first', async () => {
  const m = await loadFrontend("export {searchedTitleCount} from './src/lib/keepSearching';");
  assert.equal(m.searchedTitleCount([{titles: ['a', 'b']}, {titles: []}, {titles: ['c']}]), 3);
  assert.equal(m.searchedTitleCount([]), 0);
});

test('the activity shows status cards, a dry run notice and three tabs', () => {
  const list = source('components/arrApps/ArrAppActivity.tsx');
  assert.match(list, /export const ArrAppActivity = /);
  assert.match(list, /<Alert variant="warning"[^>]*>/);
  assert.match(list, /Dry run: nothing is removed/);
  assert.match(list, /<TabsTrigger value="attention">Needs attention/);
  assert.match(list, /<TabsTrigger value="removed">Removed lately/);
  assert.match(list, /<TabsTrigger value="searched">Searched lately/);
  assert.match(list, /title="Failed imports"/);
  assert.match(list, /title="Stuck"/);
  assert.match(list, /groupByDay\(recent, /, 'a day counts all its removals, not only those shown before Show more');
});

test('posters open a details dialog and keep their artwork clear', () => {
  const list = source('components/arrApps/ArrAppActivity.tsx');
  assert.doesNotMatch(list, /InfoButton/, 'no (i) beside each title');
  assert.doesNotMatch(list, /absolute inset-x-0 bottom-0/, 'nothing covers the bottom of a poster');
  assert.doesNotMatch(list, />Listed only</, 'Listed only is explained in the details');
  assert.match(list, /<StrikePips /);
  assert.match(list, /<button type="button"[^>]*onClick=\{\(\) => setOpen\(true\)\}/);
  const details = source('components/arrApps/StuckDetails.tsx');
  assert.match(details, /stuckProgress\(/);
  assert.match(details, /STUCK_OUTCOME_NOTES\[/);
  assert.match(details, /font-mono/, 'the release name is shown as written');
  assert.match(details, /target="_blank" rel="noopener noreferrer"/);
  assert.match(details, /arrOpenURL\(app\)/);
});
