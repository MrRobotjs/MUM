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
  assert.match(sidebar, /iconNode: <img src=\{ARR_LOOK\[app\.kind\]\.image\} alt="" className="size-4 object-contain" \/>/);
  const nav = source('components/layout/NavMain.tsx');
  assert.match(nav, /<SidebarMenuItem key=\{item\.url\}>/, 'apps may share a name, so items are keyed by address');
  assert.match(nav, /\{item\.iconNode \?\? \(item\.icon && <FontAwesomeIcon icon=\{item\.icon\} className="h-4 w-4" \/>\)\}/);
});

test('each arr app has its own page and the old Downloads address forwards', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'arr-apps\/\$appId', component: ArrAppPage/);
  assert.match(router, /path: 'downloads', component: DownloadsRedirect/);
  const page = source('pages/ArrAppPage.tsx');
  assert.match(page, /if \(!isAdministrator\) return <Navigate to=\{HOME_PATH\} replace \/>/);
  assert.match(page, /<StuckDownloadsList app=\{app\} \/>/);
  const list = source('components/discover/StuckDownloadsList.tsx');
  assert.doesNotMatch(list, /FilterButton|All servers/, 'one app per page, no server filter');
  assert.match(source('components/layout/breadcrumbs.ts'), /paths\[0\] === 'arr-apps'/);
});
