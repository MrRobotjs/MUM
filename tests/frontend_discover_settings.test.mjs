import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/discoverSettings';export {setAccessToken} from './src/store/authStore';");
const source = path => readFile(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const saved = {enabled: true, requests_enabled: true, revision: 4, radarr_ready: true, sonarr_ready: false, lidarr_ready: true, tmdb: true};

test('Discover settings', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('reads the switch and which request types an app takes', async () => {
    globalThis.fetch = async () => Response.json({data: saved});
    assert.deepEqual(await a.fetchDiscoverSettings(a.DISCOVER_SETTINGS_PATH), {enabled: true, requestsEnabled: true, revision: 4, radarrReady: true, sonarrReady: false, lidarrReady: true, tmdb: true});
    for (const data of [{...saved, enabled: 'yes'}, {...saved, requests_enabled: undefined}, {...saved, revision: 0}, {...saved, radarr_ready: 1}, {...saved, lidarr_ready: undefined}, null]) {
      globalThis.fetch = async () => Response.json({data});
      await assert.rejects(a.fetchDiscoverSettings(a.DISCOVER_SETTINGS_PATH));
    }
  });

  await t.test('changes are measured against what is saved', () => {
    const s = a.parseDiscoverSettings(saved);
    const form = a.discoverSettingsForm(s);
    assert.deepEqual(form, {enabled: true, requestsEnabled: true});
    assert.equal(a.discoverSettingsChanged(form, s), false);
    assert.equal(a.discoverSettingsChanged({enabled: false, requestsEnabled: true}, s), true);
    assert.equal(a.discoverSettingsChanged({enabled: true, requestsEnabled: false}, s), true);
  });

  await t.test('saving sends the switch with the revision', async () => {
    const sent = [];
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, await r.json()]); return Response.json({data: {saved: true}}); };
    await a.saveDiscoverSettings({enabled: true, requestsEnabled: false}, 4);
    assert.deepEqual(sent, [['PUT', '/api/settings/discover', {revision: 4, enabled: true, requests_enabled: false}]]);
  });

  await t.test('the session flags say what can be browsed and requested', () => {
    const none = {music: false, movies4K: false, tv4K: false};
    assert.deepEqual(a.discoverFeatureFrom(undefined), {discover: false, movies: false, tv: false, requests: false, ...none});
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_movies: false, request_tv: false}), {discover: true, movies: false, tv: false, requests: false, ...none});
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_movies: true, request_tv: false}), {discover: true, movies: true, tv: false, requests: true, ...none});
    // 4K needs its kind's requests on as well as a 4K server.
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_movies: true, request_tv: false, request_movies_4k: true, request_tv_4k: true}),
      {discover: true, movies: true, tv: false, music: false, requests: true, movies4K: true, tv4K: false});
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_music: true}), {discover: true, movies: false, tv: false, requests: true, ...none, music: true});
  });
});

test('Discover follows its switches across the app', async () => {
  const [router, shell, nav, settings, sidebar, titleRequest, discover, account, discord, page, card] = await Promise.all([
    'router/AppRouter.tsx', 'router/AppShell.tsx', 'components/layout/NavSettings.tsx', 'pages/AdminSettingsPage.tsx', 'components/layout/AppSidebar.tsx',
    'components/discover/TitleRequest.tsx', 'pages/DiscoverPage.tsx', 'pages/AccountSettingsPage.tsx', 'components/notifications/DestinationEditor.tsx',
    'pages/AdminSettingsDiscoverPage.tsx', 'components/discover/RequestRow.tsx'].map(source));
  assert.match(router, /path: 'settings\/discover', component: AdminSettingsDiscoverPage/);
  assert.match(router, /<AppShell discoverOnly \/>/);
  assert.match(shell, /<DiscoverGate>/);
  assert.match(router, /path: 'requests', component: \(\) => <SignedInGuard><AppShell discoverOnly \/><\/SignedInGuard>/);
  assert.match(nav, /title: 'Discover',\s+url: '\/admin\/settings\/discover'/);
  assert.match(settings, /href="\/admin\/settings\/discover"/);
  assert.match(sidebar, /useDiscoverFeature\(\)/);
  assert.match(sidebar, /discover && !isFocusedRoute/);
  assert.match(titleRequest, /allows\(title!\.media_type, fourK\)/);
  assert.doesNotMatch(discover, /MyRequests|My requests/);
  assert.match(account, /discover \? <div[^>]*><RequestNotificationsCard/);
  assert.match(discord, /Turn on requests in Settings → Discover to get these/);
  assert.doesNotMatch(page, /requests-movies|requests-tv|form\.movies|form\.tv/);
  assert.match(card, /ARR_APPS\[arr\.kind\]\.name/);
  assert.match(card, /`Waiting for download in \$\{ARR_APPS\[arr\.kind\]\.name\}`/);
});

test('Radarr and Sonarr are set up under Settings > Arr Apps', async () => {
  const [router, links, page, integrations, servers, block, goServer] = await Promise.all([
    'router/AppRouter.tsx', 'router/appLinks.ts', 'pages/AdminSettingsDiscoverPage.tsx', 'pages/AdminSettingsIntegrationsPage.tsx',
    'pages/AdminSettingsArrAppsPage.tsx', 'components/discover/RequestApps.tsx',
    readFile(new URL('../server/discover_settings.go', import.meta.url), 'utf8')].map(p => typeof p === 'string' ? source(p) : p));
  assert.match(router, /path: 'settings\/arr-apps', component: AdminSettingsArrAppsPage/);
  assert.match(links, /arrAppsSettings: '\/admin\/settings\/arr-apps'/);
  assert.match(page, /<RequestApps /);
  assert.doesNotMatch(page, /\{form\.enabled \? \(/);
  assert.doesNotMatch(integrations, /Arr|Radarr|Sonarr/);
  // Without apps, the way to add them.
  assert.match(block, /No Arr apps yet/);
  assert.match(block, /Add apps/);
  assert.match(block, /appLinks\.arrAppsSettings\(\)/);
  assert.match(servers, /title="Arr Apps"/);
  assert.doesNotMatch(servers, /Integrations/);
  assert.doesNotMatch(goServer, /on Integrations/);
});

test('Requests have their own switch beside Discover', async () => {
  const page = await source('pages/AdminSettingsDiscoverPage.tsx');
  assert.match(page, /<Switch id="requests-enabled" checked=\{form\.requestsEnabled\}/);
  assert.match(page, /Turn on requests/);
  assert.match(page, /appLinks\.arrAppsSettings\(\)[\s\S]*Manage Arr Apps/);
});

test('Discover lists every app with its Takes requests switch and request settings', async () => {
  const [block, dialog] = await Promise.all(['components/discover/RequestApps.tsx', 'components/discover/RequestSettingsDialog.tsx'].map(source));
  // One card per app in a grid, not rows in a list.
  assert.match(block, /grid gap-4 sm:grid-cols-2 xl:grid-cols-3/);
  assert.doesNotMatch(block, /divide-y/);
  assert.match(block, /ARR_LOOK\[app\.kind\]\.tint/, 'the type badge takes the app colour');
  assert.match(block, /Off: this app gets no requests\./);
  assert.match(block, /Takes requests/);
  assert.match(block, /setArrTakesRequests\(/);
  assert.match(block, /ARR_APPS\[app\.kind\]\.requests/);
  assert.match(block, /app\.is_4k \? <Badge[^>]*>4K<\/Badge>/);
  assert.match(block, /arrRequestSettingsSummary\(app\)/);
  assert.match(block, /Request settings/);
  assert.match(block, /<RequestSettingsDialog /);
  for (const label of ['Quality profile', 'Metadata profile', 'Root folder', 'Minimum availability', 'Series type', 'Season folders', 'Tags \\(optional\\)', 'Search when added', 'Tag requests', '4K app'])
    assert.match(dialog, new RegExp(label), label);
  // Only what MUM sends when it adds a title; the connection lives on the app's own page.
  assert.doesNotMatch(dialog, /label[^\n]*(Address|API key|Link address)|>Name</);
  assert.match(dialog, /saveArrApp\(/);
  assert.match(dialog, /footer=\{\[[\s\S]*Cancel[\s\S]*Save[\s\S]*\]\}/);
  const {existsSync} = await import('node:fs');
  assert.equal(existsSync(new URL('../frontend/src/components/discover/ArrAppDialog.tsx', import.meta.url)), false);
  assert.equal(existsSync(new URL('../frontend/src/components/discover/RequestServers.tsx', import.meta.url)), false);
});

test('Discover title places the icon-only report link before Block requests and the management cog', async () => {
  const [page, album, issues, block, management] = await Promise.all([
    source('pages/DiscoverTitlePage.tsx'),
    source('pages/DiscoverAlbumPage.tsx'),
    source('components/issues/TitleIssues.tsx'),
    source('components/discover/BlockTitleDialog.tsx'),
    source('components/discover/ManageTitlePanel.tsx'),
  ]);
  for (const buttons of [page, album]) assert.match(buttons, /<ManageTitleButtons [^>]*>[\s\S]*<ReportProblemButton [\s\S]*<BlockTitleButton [\s\S]*<\/ManageTitleButtons>/);
  assert.match(block, /<Button variant="outline" size="icon"[^>]*[\s\S]*?aria-label="Block requests"/);
  assert.match(issues, /<Button variant="outline" size="icon" asChild>\s*<Link [^>]*aria-label="Report a problem"[^>]*><FontAwesomeIcon[^>]*\/>\s*<\/Link>/);
  // The cog is the one way into the Manage panel; it holds the request decisions.
  assert.match(management, /\{children\}[\s\S]*icon=\{faGear\}/);
  assert.doesNotMatch(management, /ViewRequestButton/);
  // With nothing left to ask for yourself, Request only adds someone else, and says so.
  assert.match(page, /\{request\.canRequest \? 'Request' : 'Request for someone'\}/);
  assert.match(page, /\{request4K\.canRequest \? 'Request in 4K' : 'Request 4K for someone'\}/);
  // Someone else's open request can be followed, in either quality.
  assert.match(page, /<FollowRequestButton title=\{details\} allowed=\{request\.allowed\} \/>\s*<FollowRequestButton title=\{details\} allowed=\{request4K\.allowed\} fourK \/>/);
});

test('on-screen text speaks of Arr apps, not just Radarr and Sonarr', async () => {
  const files = ['components/dashboard/ArrAppsCard.tsx', 'components/discover/RequestApps.tsx', 'components/integrations/TMDBIntegrationCard.tsx',
    'components/users/RequestNotificationsCard.tsx', 'pages/AdminSettingsArrAppsPage.tsx', 'pages/AdminSettingsDiscoverPage.tsx', 'pages/AdminSettingsPage.tsx',
    'pages/ArrAppsOverviewPage.tsx', 'pages/DiscoverPage.tsx'];
  for (const file of files) {
    const text = (await source(file)).split('\n').filter(line => !/^\s*(\/\/|\*|\/\*\*)/.test(line)).join('\n');
    assert.doesNotMatch(text, /Radarr (or|and) Sonarr/, file);
  }
  const block = await source('components/discover/RequestApps.tsx');
  assert.match(block, /aria-label="Takes requests"/, 'the switch keeps its name for screen readers');
  assert.doesNotMatch(block, /<Label[^>]*>Takes requests<\/Label>/, 'no visible Takes requests text');
  assert.doesNotMatch(block, /border-primary/, 'no blue border on the app that takes requests');
});
