import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// A server's Users table is a TanStack table run in manual mode: it renders
// the server's page with the chosen columns and asks the server for the
// sorting and page it holds.
async function load() {
  return loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {ServerUsersCard} from './src/components/servers/ServerUsersCard';
export const render=()=>renderToString(React.createElement(ServerUsersCard,{serverId:2,serverSlug:'plex/plex++',serviceType:'plex',onSync(){},syncing:false,syncDisabled:false}));
export {serverAccountSort} from './src/lib/serverAccounts';export {setAccessToken} from './src/store/authStore';
`, {mock: {
    filter: s => s === 'swr' || s === '@tanstack/react-router' || /contexts\/AuthContext$|hooks\/useAccountDisplay$|hooks\/useActivityHistory$|users\/AccountAvatar$|users\/UserCard$|users\/EditUsersModal$/.test(s),
    module: s => s === 'swr' ? 'export default (key)=>{globalThis.usersTable.key=key;return {data:globalThis.usersTable.data,isLoading:false,mutate:async()=>{}};};'
      : s === '@tanstack/react-router' ? `import React from 'react';export const useNavigate=()=>p=>{globalThis.usersTable.navigation=p};export const Link=p=>React.createElement('a',{href:p.to.replace('$serverType',p.params?.serverType??'').replace('$serverId',p.params?.serverId??'').replace('$username',p.params?.username??'')+(p.search?.id?'?id='+p.search.id:'')},p.children);`
      : /AuthContext$/.test(s) ? "export const useAuth=()=>({user:{uuid:'admin'},hasPermission:p=>!globalThis.usersTable.held||globalThis.usersTable.held.includes(p),hasAnyPermission:(...p)=>!globalThis.usersTable.held||p.some(x=>globalThis.usersTable.held.includes(x))});"
      : /useActivityHistory$/.test(s) ? "export const useActivityCurrent=(scope,server,target,enabled)=>{globalThis.usersTable.activityEnabled=enabled;return {page:globalThis.usersTable.activity}};"
      : /AccountAvatar$/.test(s) ? "import React from 'react';export const AvatarName=p=>React.createElement('span',null,p.name);"
      : /UserCard$/.test(s) ? "import React from 'react';export const UserCard=p=>{globalThis.usersTable.cards.push(p);return React.createElement('div',null,p.user.username)};"
      : /EditUsersModal$/.test(s) ? "export const EditUsersModal=()=>null;"
      : "export const useAccountDisplay=()=>({formatTimestamp:v=>'AT:'+v,formatRelative:v=>'AGO:'+v});",
  }});
}

const account = (uuid, username) => ({uuid, username, email: `${username}@example.test`, is_active: true, access_expires_at: null, plays: 3, watch_seconds: 600,
  last_streamed_at: null, last_played: null, last_ip: '10.0.0.1', last_platform: 'Roku', last_player: 'TV', linked_profile: null, libraries: [], has_all_libraries: true, library_policy_known: true, avatar_url: null,
  created_at: '2026-01-01', service_join_date: null, mum_last_login_at: null, notes: null, badges: []});
const page = (extra = {}) => ({server_id: 2, server_name: 'Plex++', service_type: 'plex', live: true, records: 'all', page: 1, page_size: 25, total_items: 2, total_pages: 1,
  items: [account('11111111-1111-4111-8111-111111111111', 'alpha'), account('22222222-2222-4222-8222-222222222222', 'beta')], ...extra});
const headers = html => [...html.matchAll(/<th[^>]*>.*?<\/th>/g)].map(h => h[0].replace(/<[^>]+>/g, '').replace(/<!-- -->/g, ''));

test('server users table', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  const before = globalThis.localStorage;
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } globalThis.localStorage = before; delete globalThis.usersTable; });
  const m = await load();
  m.setAccessToken('session');
  const storage = hidden => { globalThis.localStorage = {getItem: k => k === 'mum.server-users.columns' ? JSON.stringify(hidden) : k === 'mum.server-users.view' ? 'table' : null, setItem() {}}; };

  await t.test('defaults to cards when no view is saved', () => {
    globalThis.localStorage = {getItem: () => null, setItem() {}};
    globalThis.usersTable = {data: page(), cards: []};
    assert.match(m.render(), /aria-label="Show table"/);
    assert.equal(globalThis.usersTable.cards.length, 2);
  });

  await t.test('renders every column, sorted by user, and asks for that sort and page', () => {
    storage([]);
    globalThis.usersTable = {data: page()};
    const html = m.render();
    assert.match(html, /aria-label="Show cards"/);
    // The first column holds the select-this-page checkbox.
    assert.deepEqual(headers(html), ['', 'User', 'Username', 'Email', 'Last Streamed', 'Last Played', 'Last Known IP', 'Last Platform', 'Last Player', 'Plays', 'Watch Time', 'Libraries', 'Access Expires']);
    assert.match(html, /<th[^>]*aria-sort="ascending"[^>]*>.*?User/);
    assert.match(html, /alpha@example\.test.*beta@example\.test/s);
    assert.match(html, /href="\/admin\/servers\/plex\/plex\+\+\/users\/alpha"/);
    assert.match(html, /10\.0\.0\.1/);
    const [, , , server, records, search, sort, number, size] = globalThis.usersTable.key;
    assert.deepEqual({server, records, search, sort, number, size}, {server: 2, records: 'all', search: '', sort: 'username_asc', number: 1, size: 25});
  });

  await t.test('only duplicate usernames include an account ID', () => {
    storage([]); const row=account('11111111-1111-4111-8111-111111111111','alpha');
    globalThis.usersTable={data:page({items:[{...row,duplicate_username:true}]})};
    assert.match(m.render(), /users\/alpha\?id=11111111-1111-4111-8111-111111111111/);
    assert.match(m.render().replace(/<!-- -->/g, ''), /ID: 11111111-1111-4111-8111-111111111111/);
    globalThis.usersTable={data:page({items:[{...row,duplicate_username:false}]})};
    assert.doesNotMatch(m.render(), /users\/alpha\?id=/);
  });

  await t.test('card view uses the same page and keeps server-specific profile links', () => {
    globalThis.localStorage = {getItem: k => k === 'mum.server-users.view' ? 'cards' : null, setItem() {}};
    const row = {...account('11111111-1111-4111-8111-111111111111', 'alpha'), duplicate_username: true, libraries: ['Movies'], has_all_libraries: false,
      service_join_date: '2025-01-01', badges: [{service_type: 'plex', badge: 'downloads', name: 'Downloads', description: null, color: null, icon: null, badge_style: 'default', server_nickname: 'Plex++'}]};
    globalThis.usersTable = {data: page({items: [row], total_items: 60, total_pages: 3}), cards: []};
    const html = m.render();
    assert.match(html, /aria-label="Show table"/);
    assert.match(html, /aria-label="Sort users"/);
    assert.match(html, /Page <!-- -->1<!-- --> of <!-- -->3/);
    assert.equal(globalThis.usersTable.cards.length, 1);
    assert.deepEqual(globalThis.usersTable.cards[0].user.libraries, ['Movies']);
    assert.equal(globalThis.usersTable.cards[0].user.service_join_date, '2025-01-01');
    // Only this server: no MUM roles, other servers or MUM sign-in time.
    assert.deepEqual(globalThis.usersTable.cards[0].user.roles, []);
    assert.equal(globalThis.usersTable.cards[0].user.badges[0].badge, 'downloads');
    assert.equal(globalThis.usersTable.cards[0].user.linked_accounts, undefined);
    assert.equal(globalThis.usersTable.cards[0].showMumSignIn, false);
    globalThis.usersTable.cards[0].onOpenProfile();
    assert.deepEqual(globalThis.usersTable.navigation.search, {id: row.uuid});
    assert.equal(globalThis.usersTable.navigation.params.username, 'alpha');
    assert.equal(globalThis.usersTable.key[3], 2);
    assert.equal(globalThis.usersTable.activityEnabled, true);
  });

  await t.test('card view shows the account’s fresh playback', () => {
    globalThis.localStorage = {getItem: k => k === 'mum.server-users.view' ? 'cards' : null, setItem() {}};
    const row = account('11111111-1111-4111-8111-111111111111', 'alpha');
    globalThis.usersTable = {data: page({items: [row]}), cards: [], activity: {
      servers: [{server_id: '2', provider: 'plex', freshness: 'fresh'}],
      items: [{server_id: '2', service_uuid: row.uuid, ended_observation_at: null, title: 'A film', paused: false, last_observed_at: '2026-01-01', position_ticks: '10', duration_ticks: '100'}],
    }};
    m.render();
    assert.equal(globalThis.usersTable.cards[0].nowPlaying.mediaTitle, 'A film');
    assert.equal(globalThis.usersTable.cards[0].nowPlaying.progress, 10);
  });

  await t.test('does not describe an unknown library policy as zero libraries', () => {
    storage([]);
    globalThis.usersTable={data:page({items:[{...account('11111111-1111-4111-8111-111111111111','alpha'),has_all_libraries:false,library_policy_known:false}]})};
    const html=m.render(); assert.match(html,/Library access unavailable/); assert.doesNotMatch(html,/0 selected/);
  });

  await t.test('hides the columns only MUM fills when the server isn’t recorded live', () => {
    storage([]);
    globalThis.usersTable = {data: page({live: false})};
    const shown = headers(m.render());
    for (const column of ['Last Known IP', 'Last Platform', 'Last Player', 'Watch Time']) assert.ok(!shown.includes(column), column);
    assert.ok(shown.includes('Plays'));
  });

  await t.test('keeps the columns the viewer hid, never the user column', () => {
    storage(['email', 'plays', 'user']);
    globalThis.usersTable = {data: page()};
    const shown = headers(m.render());
    assert.ok(!shown.includes('Email') && !shown.includes('Plays'));
    assert.deepEqual(shown.slice(0, 2), ['', 'User']);
  });

  await t.test('someone who only views servers reads the accounts and changes nothing', () => {
    storage([]);
    globalThis.usersTable = {data: page(), cards: [], held: ['view_media_servers']};
    const html = m.render();
    assert.doesNotMatch(html, /Last Known IP|10\.0\.0\.1|Last Played|type="button" role="checkbox"|Sync users|Purge|href="/);
    assert.match(html, /alpha/);
    assert.equal(globalThis.usersTable.activityEnabled, false);
    globalThis.localStorage = {getItem: () => null, setItem() {}};
    m.render();
    assert.equal(globalThis.usersTable.cards[0].onEdit, undefined);
    assert.equal(globalThis.usersTable.cards[0].onToggleSelection, undefined);
    globalThis.usersTable = {data: page(), cards: [], held: ['view_users']};
    m.render();
    assert.equal(globalThis.usersTable.key, null, 'the list belongs to View Media Servers');
  });

  await t.test('pages from the server’s total', () => {
    storage([]);
    globalThis.usersTable = {data: page({total_items: 60, total_pages: 3})};
    assert.match(m.render(), /Page <!-- -->1<!-- --> of <!-- -->3/);
  });

  await t.test('maps a table sort to the server’s sort', () => {
    assert.equal(m.serverAccountSort(undefined), 'username_asc');
    assert.equal(m.serverAccountSort({id: 'user', desc: true}), 'username_desc');
    assert.equal(m.serverAccountSort({id: 'lastStreamed', desc: true}), 'last_streamed_desc');
    assert.equal(m.serverAccountSort({id: 'lastIp', desc: false}), 'last_ip_asc');
    assert.equal(m.serverAccountSort({id: 'toString', desc: false}), 'username_asc');
  });
});
