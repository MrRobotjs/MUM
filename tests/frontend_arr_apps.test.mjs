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
  const m = await loadFrontend("export {arrAppSlug, findArrApp} from './src/lib/arrServers';");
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
  assert.match(sidebar, /const \{ servers: arrApps \} = useArrServers\(isAdministrator\)/);
  assert.match(sidebar, /const \{ stuck \} = useStuckDownloads\(isAdministrator && arrApps\.length > 0\)/);
  assert.match(sidebar, /<NavMain items=\{arrAppItems\} label="Arr Apps" \/>/);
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

test('the page header shows the app, its health and version, and opens the app in a new tab', () => {
  const page = source('pages/ArrAppPage.tsx');
  assert.match(page, /icon=\{<ArrMark kind=\{app\.kind\} className="size-9" \/>\}/);
  assert.match(page, /href=\{arrOpenURL\(app\)\} target="_blank" rel="noopener noreferrer"/);
  assert.match(page, />Open \{ARR_APPS\[app\.kind\]\.name\}</);
  assert.match(page, /aria-label=\{`\$\{app\.name\} settings`\}/);
  assert.match(page, /app\.version \? `v\$\{app\.version\}` : ''/);
  assert.doesNotMatch(page, /Downloads \$\{app\.name\} is stuck on/, 'the name is not repeated in a description');
  assert.match(source('components/common/PageHeader.tsx'), /icon\?: ReactNode/);
});

test('arr health reads as connected, unreachable, off or not checked', async () => {
  const m = await loadFrontend("export {ARR_HEALTH} from './src/lib/arrServers';");
  assert.deepEqual(Object.fromEntries(Object.entries(m.ARR_HEALTH).map(([k, v]) => [k, v.label])),
    {online: 'Connected', offline: 'Unreachable', disabled: 'Turned off', unchecked: 'Not checked yet'});
});

test('radarr sits on a light disc so its dark outline shows on a dark theme', () => {
  const look = source('components/discover/RequestServers.tsx');
  assert.match(look, /radarr: \{ image: '\/images\/arr\/radarr\.png', tint: '[^']+', disc: true \}/);
  assert.match(look, /sonarr: \{ image: '\/images\/arr\/sonarr\.png', tint: '[^']+', disc: false \}/);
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

test('posters say why, and show the release name on request', () => {
  const list = source('components/arrApps/ArrAppActivity.tsx');
  assert.match(list, /<PosterCaption name=\{name\} detail=\{detail\} release=\{item\.title\} line=\{item\.note\} \/>/);
  assert.match(list, /line=\{r\.note \? `\$\{STUCK_REASONS\[r\.reason\]\} · \$\{r\.note\}` : STUCK_REASONS\[r\.reason\]\}/);
  assert.match(list, /<InfoButton title="Release name" label=\{`Release name for \$\{name\}`\}>/);
  assert.match(list, /<p className="font-mono text-xs break-all">\{release\}<\/p>/);
});
