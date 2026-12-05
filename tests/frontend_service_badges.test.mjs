import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Badges: what servers report about their accounts, with one look per service.
const load = () => loadFrontend("export * from './src/lib/serviceBadges'");
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

const look = (extra = {}) => ({badge: 'downloads', name: 'Downloads', description: null, color: null, icon: 'fa-solid fa-download', badge_style: 'default', ...extra});
const catalog = (extra = {}) => ({revision: '3', can_edit: true, services: [{service_type: 'plex', badges: [look({badge: 'home_user', name: 'Home User', color: '#a855f7'}), look()]}], ...extra});

test('the badge catalogue is checked before use', async () => {
  const {parseBadgeCatalog} = await load();
  const parsed = parseBadgeCatalog(catalog());
  assert.equal(parsed.revision, '3');
  assert.equal(parsed.canEdit, true);
  assert.equal(parsed.services[0].serviceType, 'plex');
  assert.equal(parsed.services[0].badges[1].color, null);
  for (const bad of [
    catalog({revision: 3}),
    catalog({can_edit: 'yes'}),
    catalog({services: [{service_type: 'plex', badges: [look({badge: 'admin'})]}]}),
    catalog({services: [{service_type: 'plex', badges: [look({color: 'red'})]}]}),
    catalog({services: [{service_type: 'plex', badges: [look({badge_style: 'glow'})]}]}),
    catalog({services: [{service_type: 'Plex!', badges: []}]}),
  ]) assert.throws(() => parseBadgeCatalog(bad), /Unexpected badges/);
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

test('a badge change sends the revision it was edited from', async () => {
  const sent = [];
  const m = await loadFrontend("export * from './src/lib/serviceBadges'", {mock: {filter: s => /util\/apiClient$/.test(s), module: () =>
    "export const requestJson=async(url,init)=>{globalThis.badgeRequests.push({url,init});return {data:{revision:'4',can_edit:true,services:[]}}};"}});
  globalThis.badgeRequests = sent;
  const base = m.parseBadgeCatalog(catalog());
  const fresh = await m.changeBadgeLook(base, 'plex', 'downloads', {name: 'Can Download', description: null, color: null, icon: null, badge_style: 'fill'});
  assert.equal(fresh.revision, '4');
  assert.equal(sent[0].url, '/api/badges/plex/downloads');
  assert.equal(sent[0].init.method, 'PUT');
  assert.deepEqual(JSON.parse(sent[0].init.body), {expected_revision: '3', name: 'Can Download', description: null, color: null, icon: null, badge_style: 'fill'});
  await assert.rejects(m.changeBadgeLook({...base, canEdit: false}, 'plex', 'downloads', {name: 'X', description: null, color: null, icon: null, badge_style: 'default'}), /Only the owner/);
});

test('Badges sits just above Roles in Settings and has its pages', () => {
  const nav = source('components/layout/NavSettings.tsx');
  assert.ok(nav.indexOf("url: '/admin/settings/badges'") > 0 && nav.indexOf("url: '/admin/settings/badges'") < nav.indexOf("url: '/admin/settings/roles'"));
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/badges', component: AdminSettingsBadgesPage/);
  assert.match(router, /path: 'settings\/badges\/\$serviceType\/\$badge', component: AdminSettingsBadgeEditPage/);
});

test('a badge without its own colour uses the service colour', () => {
  const badge = source('components/common/Badge.tsx');
  assert.match(badge, /export const ServiceBadge/);
  assert.match(badge, /color=\{`bg-\$\{badge\.service_type\}`\}/);
});
