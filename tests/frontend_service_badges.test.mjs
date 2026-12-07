import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Badges: what servers report about their accounts, with fixed looks in the
// server's colour.
const load = () => loadFrontend("export * from './src/lib/serviceBadges'");
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

const look = (extra = {}) => ({badge: 'downloads', name: 'Downloads', description: null, color: null, icon: 'fa-solid fa-download', badge_style: 'default', ...extra});
const reported = (extra = {}) => ({badge: 'downloads', name: 'Downloads', description: 'Allowed to download from this server.', icon: 'fa-solid fa-download', badge_style: 'default', count: 3, ...extra});
const catalog = (servers) => ({servers: servers ?? [
  {server_id: 1, server_nickname: 'Tofa++', service_type: 'plex', color: '#112233', badges: [reported({badge: 'home_user', name: 'Home User', count: 0}), reported()]},
  {server_id: 2, server_nickname: 'Second Plex', service_type: 'plex', color: null, badges: [reported()]},
  {server_id: 3, server_nickname: 'Jelly', service_type: 'jellyfin', color: null, badges: [reported({count: 9})]},
]});

test('the badge catalogue lists each server and is checked before use', async () => {
  const {parseBadgeCatalog} = await load();
  const parsed = parseBadgeCatalog(catalog());
  assert.equal(parsed.servers.length, 3);
  assert.equal(parsed.servers[0].serverNickname, 'Tofa++');
  assert.equal(parsed.servers[0].color, '#112233');
  assert.equal(parsed.servers[0].badges[0].count, 0);
  assert.equal(parsed.servers[2].badges[0].count, 9);
  const server = (extra) => catalog([{server_id: 1, server_nickname: 'P', service_type: 'plex', color: null, badges: [reported()], ...extra}]);
  for (const bad of [
    {},
    server({server_id: '1'}),
    server({color: 'red'}),
    server({service_type: 'Plex!'}),
    server({badges: [reported({badge: 'admin'})]}),
    server({badges: [reported({count: -1})]}),
    server({badges: [reported({badge_style: 'glow'})]}),
  ]) assert.throws(() => parseBadgeCatalog(bad), /Unexpected badges/);
});

test('the Users badge filter offers each service once', async () => {
  const {parseBadgeCatalog, badgeFilterGroups} = await load();
  const groups = badgeFilterGroups(parseBadgeCatalog(catalog()));
  assert.deepEqual(groups.map(g => g.serviceType), ['plex', 'jellyfin']);
  assert.deepEqual(groups[0].badges.map(b => b.badge), ['home_user', 'downloads']);
  assert.deepEqual(badgeFilterGroups(undefined), []);
});

test('account badges keep their server and fall back to an empty list', async () => {
  const {parseAccountBadges} = await load();
  assert.deepEqual(parseAccountBadges(undefined), []);
  const [badge] = parseAccountBadges([{...look(), service_type: 'jellyfin', server_nickname: 'Jelly'}]);
  assert.equal(badge.service_type, 'jellyfin');
  assert.equal(badge.server_nickname, 'Jelly');
  assert.throws(() => parseAccountBadges([{...look(), service_type: 'jellyfin', badge: 'owner'}]), /Unexpected badges/);
  assert.throws(() => parseAccountBadges({}), /Unexpected badges/);
});

test('the Users page filter names one service badge', async () => {
  const {badgeFilterValue, parseBadgeFilter} = await load();
  assert.equal(badgeFilterValue('plex', 'home_user'), 'plex.home_user');
  assert.deepEqual(parseBadgeFilter('plex.home_user'), {serviceType: 'plex', badge: 'home_user'});
  assert.equal(parseBadgeFilter('plex.admin'), null);
  assert.equal(parseBadgeFilter('downloads'), null);
});

test('Badges sits just above Roles in Settings and has its pages', () => {
  const nav = source('components/layout/NavSettings.tsx');
  assert.ok(nav.indexOf("url: '/admin/settings/badges'") > 0 && nav.indexOf("url: '/admin/settings/badges'") < nav.indexOf("url: '/admin/settings/roles'"));
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/badges', component: AdminSettingsBadgesPage/);
  assert.doesNotMatch(router, /AdminSettingsBadgeEditPage|settings\/badges\/\$serviceType/);
});

test('the Badges page shows each server in its colour with counts that open Users', () => {
  const page = source('pages/AdminSettingsBadgesPage.tsx');
  assert.match(page, /<Card style=\{serverColorStyle\(server\.serviceType, server\.color\)\}>/);
  assert.match(page, /color: server\.color, service_type: server\.serviceType/);
  assert.match(page, /search=\{\{ badge: badgeFilterValue\(server\.serviceType, badge\.badge\), server: String\(server\.serverId\) \}\}/);
  assert.doesNotMatch(page, /Edit|changeBadgeLook|navigate\(/);
  const users = source('pages/UsersListPage.tsx');
  assert.match(users, /useState\(\(\) => \(urlParams\.badge && parseBadgeFilter\(urlParams\.badge\) \? urlParams\.badge : ''\)\)/);
  assert.match(users, /search: \(prev\) => \(\{ \.\.\.prev, badge: undefined, server: undefined \}\)/);
});

test('a badge without its own colour uses the service colour', () => {
  const badge = source('components/common/Badge.tsx');
  assert.match(badge, /export const ServiceBadge/);
  assert.match(badge, /color=\{`bg-\$\{badge\.service_type\}`\}/);
});
