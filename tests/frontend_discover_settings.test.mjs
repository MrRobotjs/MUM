import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/discoverSettings';export {setAccessToken} from './src/store/authStore';");
const source = path => readFile(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const saved = {enabled: true, movies: true, tv: false, revision: 4, radarr_ready: true, sonarr_ready: false, tmdb: true};

test('Discover settings', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('reads the switches and what each request type needs', async () => {
    globalThis.fetch = async () => Response.json({data: saved});
    assert.deepEqual(await a.fetchDiscoverSettings(a.DISCOVER_SETTINGS_PATH), {enabled: true, movies: true, tv: false, revision: 4, radarrReady: true, sonarrReady: false, tmdb: true});
    for (const data of [{...saved, enabled: 'yes'}, {...saved, revision: 0}, {...saved, radarr_ready: 1}, null]) {
      globalThis.fetch = async () => Response.json({data});
      await assert.rejects(a.fetchDiscoverSettings(a.DISCOVER_SETTINGS_PATH));
    }
  });

  await t.test('a request type needs its Radarr or Sonarr to be turned on', () => {
    const s = a.parseDiscoverSettings(saved);
    assert.equal(a.discoverSettingsProblem({enabled: true, movies: true, tv: true}, s), 'Add a Sonarr server first');
    assert.equal(a.discoverSettingsProblem({enabled: true, movies: false, tv: false}, s), null);
    const noRadarr = a.parseDiscoverSettings({...saved, movies: false, radarr_ready: false});
    assert.equal(a.discoverSettingsProblem({enabled: true, movies: true, tv: false}, noRadarr), 'Add a Radarr server first');
    // One already on may stay on after Radarr goes away.
    const lost = a.parseDiscoverSettings({...saved, radarr_ready: false});
    assert.equal(a.discoverSettingsProblem({enabled: true, movies: true, tv: false}, lost), null);
  });

  await t.test('changes are measured against what is saved', () => {
    const s = a.parseDiscoverSettings(saved);
    const form = a.discoverSettingsForm(s);
    assert.equal(a.discoverSettingsChanged(form, s), false);
    assert.equal(a.discoverSettingsChanged({...form, movies: false}, s), true);
  });

  await t.test('saving sends every switch with the revision', async () => {
    const sent = [];
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, await r.json()]); return Response.json({data: {saved: true}}); };
    await a.saveDiscoverSettings({enabled: true, movies: false, tv: false}, 4);
    assert.deepEqual(sent, [['PUT', '/api/settings/discover', {revision: 4, enabled: true, movies: false, tv: false}]]);
  });

  await t.test('the session flags say what can be browsed and requested', () => {
    const none = {movies4K: false, tv4K: false};
    assert.deepEqual(a.discoverFeatureFrom(undefined), {discover: false, movies: false, tv: false, requests: false, ...none});
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_movies: false, request_tv: false}), {discover: true, movies: false, tv: false, requests: false, ...none});
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_movies: true, request_tv: false}), {discover: true, movies: true, tv: false, requests: true, ...none});
    // 4K needs its kind's requests on as well as a 4K server.
    assert.deepEqual(a.discoverFeatureFrom({discover: true, request_movies: true, request_tv: false, request_movies_4k: true, request_tv_4k: true}),
      {discover: true, movies: true, tv: false, requests: true, movies4K: true, tv4K: false});
  });
});

test('Discover follows its switches across the app', async () => {
  const [router, shell, nav, settings, sidebar, titleRequest, discover, account, discord, page, card] = await Promise.all([
    'router/AppRouter.tsx', 'router/AppShell.tsx', 'components/layout/NavSettings.tsx', 'pages/AdminSettingsPage.tsx', 'components/layout/AppSidebar.tsx',
    'components/discover/TitleRequest.tsx', 'pages/DiscoverPage.tsx', 'pages/AccountPage.tsx', 'components/notifications/DestinationEditor.tsx',
    'pages/AdminSettingsDiscoverPage.tsx', 'components/discover/RequestCard.tsx'].map(source));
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
  assert.match(account, /requests \? <RequestNotificationsCard/);
  assert.match(discord, /Turn on requests in Settings → Discover to get these/);
  assert.match(page, /disabled=\{saving \|\| !form\.enabled \|\| \(!form\.movies && !saved\.radarrReady\)\}/);
  assert.match(card, /Downloaded in \{arrName\}/);
  assert.match(card, /Waiting for download in \{arrName\}/);
});

test('Radarr and Sonarr are set up under Discover settings', async () => {
  const [router, links, page, integrations, servers, block, goServer] = await Promise.all([
    'router/AppRouter.tsx', 'router/appLinks.ts', 'pages/AdminSettingsDiscoverPage.tsx', 'pages/AdminSettingsIntegrationsPage.tsx',
    'pages/AdminSettingsArrServersPage.tsx', 'components/discover/RequestServers.tsx',
    readFile(new URL('../server/discover_settings.go', import.meta.url), 'utf8')].map(p => typeof p === 'string' ? source(p) : p));
  assert.match(router, /path: 'settings\/discover\/\$kind', component: AdminSettingsArrServersPage/);
  assert.match(links, /arrServers: '\/admin\/settings\/discover\/\$kind'/);
  // Each request switch sits on the servers it sends to.
  assert.match(page, /id="requests-movies"[\s\S]*?<RequestServers kind="radarr"/);
  assert.match(page, /id="requests-tv"[\s\S]*?<RequestServers kind="sonarr"/);
  assert.doesNotMatch(page, /\{form\.enabled \? \(/);
  assert.doesNotMatch(integrations, /Arr|Radarr|Sonarr/);
  assert.match(block, /Manage \$\{app\.name\}|`Manage \$\{app\.name\}`/);
  assert.match(servers, /Back to Discover/);
  assert.doesNotMatch(servers, /Integrations/);
  assert.doesNotMatch(goServer, /on Integrations/);
});

test('Discover title places the icon-only report link before Block requests and the management cog', async () => {
  const [page, management] = await Promise.all([
    source('pages/DiscoverTitlePage.tsx'),
    source('components/discover/ManageTitlePanel.tsx'),
  ]);
  assert.match(page, /<ManageTitleButtons [^>]*>[\s\S]*aria-label="Report a problem"[\s\S]*aria-label="Block requests"[\s\S]*<\/ManageTitleButtons>/);
  assert.match(page, /<Button variant="outline" size="icon" asChild>\s*<Link [^>]*aria-label="Report a problem"[^>]*><FontAwesomeIcon[^>]*\/>\s*<\/Link>/);
  // The cog is the one way into the Manage panel; it holds the request decisions.
  assert.match(management, /\{children\}[\s\S]*icon=\{faGear\}/);
  assert.doesNotMatch(management, /ViewRequestButton/);
  // With nothing left to ask for yourself, Request only adds someone else, and says so.
  assert.match(page, /\{request\.canRequest \? 'Request' : 'Request for someone'\}/);
  assert.match(page, /\{request4K\.canRequest \? 'Request in 4K' : 'Request 4K for someone'\}/);
  // Someone else's open request can be followed, in either quality.
  assert.match(page, /<FollowRequestButton title=\{details\} allowed=\{request\.allowed\} \/>\s*<FollowRequestButton title=\{details\} allowed=\{request4K\.allowed\} fourK \/>/);
});
