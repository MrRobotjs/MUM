import assert from 'node:assert/strict';
import test from 'node:test';
import {existsSync, readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const source = (path) => readFileSync(`frontend/src/${path}`, 'utf8');
const load = () => loadFrontend("export * from './src/lib/arrApps';");
const sonarr = (extra = {}) => ({id: 4, kind: 'sonarr', name: 'Sonarr++', url: 'http://sonarr.lan:8989', key_set: true, is_default: true, enabled: true, quality_profile_id: 4, metadata_profile_id: 0, root_folder: '/tv', tags: [], minimum_availability: null, series_type: 'standard', season_folders: true, search_on_add: true, is_4k: false, tag_requests: false, request_deletion: 'mum', link_url: '', version: '4.0.20', revision: 3, ...extra});
const inspection = {version: '4.0.20', quality_profiles: [{id: 6, name: 'HD-1080p'}, {id: 7, name: 'Ultra-HD'}], metadata_profiles: [], root_folders: [{path: '/tv', free_space: 10}, {path: '/anime', free_space: 5}], tags: []};

test('Settings > Arr Apps has a list and a page per app, and the old per-kind page is gone', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/arr-apps', component: AdminSettingsArrAppsPage/);
  assert.match(router, /path: 'settings\/arr-apps\/\$appId',\s*component: AdminSettingsArrAppPage/);
  assert.doesNotMatch(router, /settings\/discover\/\$kind/);
  const links = source('router/appLinks.ts');
  assert.match(links, /arrAppsSettings: '\/admin\/settings\/arr-apps'/);
  assert.match(links, /arrAppSettings: \(appId: string, tab\?: ArrAppSettingsTab\)/);
  assert.doesNotMatch(links, /settings\/discover\/\$kind/);
  assert.equal(existsSync('frontend/src/pages/AdminSettingsArrAppPage.tsx'), true);
});

test('the settings sidebar lists Arr Apps right after Media Servers, for administrators', () => {
  const nav = source('components/layout/NavSettings.tsx');
  const media = nav.indexOf("title: 'Media Servers'");
  const arr = nav.indexOf("title: 'Arr Apps'");
  const next = nav.indexOf("title: 'Integrations'");
  assert.ok(media > 0 && arr > media && arr < next, 'Arr Apps sits between Media Servers and Integrations');
  assert.match(nav.slice(arr, next), /url: appPaths\.arrAppsSettings[\s\S]*permission: 'administrator'/);
});

test('the Arr Apps list shows each app with its jobs and the ways in', () => {
  const page = source('pages/AdminSettingsArrAppsPage.tsx');
  assert.match(page, /title="Arr Apps"/);
  assert.match(page, /Add app/);
  assert.match(page, /<AddArrAppDialog/);
  const card = source('components/arrApps/ArrAppSettingsCard.tsx');
  for (const label of ['Requests', 'Keep searching', 'Stuck downloads', 'View activity', 'Settings']) assert.match(card, new RegExp(label));
  assert.match(card, /arrRequestsSummary\(app\)/);
  assert.match(card, /<ArrAppStatusLine/);
});

test('Add app is a short dialog that opens the new app afterwards', () => {
  const dialog = source('components/arrApps/AddArrAppDialog.tsx');
  assert.match(dialog, /icon=\{/);
  assert.match(dialog, /footer=\{\[\s*<Button key="cancel"[\s\S]*<Button key="add"/, 'Cancel then Add in the footer');
  assert.match(dialog, /Test connection/);
  assert.match(dialog, /newArrAppValues\(/);
  assert.match(dialog, /navigate\(appLinks\.arrAppSettings\(/);
  assert.doesNotMatch(dialog, /Quality profile|Root folder/, 'request settings are not asked for here');
});

test("an app's settings page has Connection, Keep searching and Stuck downloads tabs, and Connection saves with the bar", () => {
  const page = source('pages/AdminSettingsArrAppPage.tsx');
  assert.match(page, /'connection'.*'keep-searching'.*'stuck-downloads'/s);
  assert.match(page, /<ArrAppStatusLine/);
  assert.match(page, /View activity/);
  assert.match(page, /Remove/);
  const form = source('components/arrApps/ArrAppConnectionForm.tsx');
  assert.match(form, /<UnsavedChangesBar/);
  assert.match(form, /arrConnectionChanged\(/);
  assert.match(form, /<CardActions>[\s\S]*Test connection[\s\S]*<\/CardActions>/, 'Test sits in the card it acts on');
  for (const label of ['Name', 'Address', 'API key', 'Link address \\(optional\\)']) assert.match(form, new RegExp(label));
});

test('every type of app can be added, has every job and can take requests', () => {
  const dialog = source('components/arrApps/AddArrAppDialog.tsx');
  assert.match(dialog, /ARR_KINDS\.map\(/, 'the types come from one list');
  const page = source('pages/AdminSettingsArrAppPage.tsx');
  assert.doesNotMatch(page, /hasArrJobs/, 'every type of app has every tab');
  const card = source('components/arrApps/ArrAppSettingsCard.tsx');
  assert.doesNotMatch(card, /yet/);
  assert.match(card, /<Row label="Requests">\{arrRequestsSummary\(app\)\}/);
  const discover = source('components/discover/RequestApps.tsx');
  assert.match(discover, /hasRequestSettings\(app\)/, 'an app without request settings can’t be turned on');
  assert.match(discover, /Choose its request settings first/);
});

test('the app page gear opens its settings', () => {
  const page = source('pages/ArrAppPage.tsx');
  assert.match(page, /appLinks\.arrAppSettings\(/);
  assert.match(page, /<ArrAppStatusLine/);
});

test('connection values and a new app', async () => {
  const a = await load();
  const app = sonarr();
  const form = a.arrConnectionOf(app);
  assert.equal(a.arrConnectionChanged(app, form), false);
  assert.equal(a.arrConnectionChanged(app, {...form, name: 'Shows'}), true);
  assert.equal(a.arrConnectionChanged(app, {...form, url: 'http://sonarr.lan:8989/'}), false, 'a trailing slash is not a change');
  assert.equal(a.arrConnectionChanged(app, {...form, api_key: 'new'}), true);
  assert.deepEqual(a.withArrConnection(app, {...form, name: 'Shows'}).root_folder, '/tv', 'request settings stay');
  const values = a.newArrAppValues('sonarr', {name: 'Sonarr', url: 'http://s', api_key: 'k'}, inspection, true);
  assert.equal(values.quality_profile_id, 6);
  assert.equal(values.root_folder, '/tv');
  assert.equal(values.is_default, true);
  assert.throws(() => a.newArrAppValues('sonarr', {name: 'S', url: 'http://s', api_key: 'k'}, {...inspection, root_folders: []}, false));
  assert.equal(a.arrRequestsSummary(app), 'TV shows · on');
  assert.equal(a.arrRequestsSummary(sonarr({is_4k: true, is_default: false})), 'TV shows in 4K · off');
});
