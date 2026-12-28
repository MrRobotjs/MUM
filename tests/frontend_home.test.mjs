import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const server = (extra = {}) => ({server_id: 1, server_name: 'Home', service_type: 'plex', server_color: '', username: 'kim', state: 'ready', url: 'https://app.plex.tv', access_ends_at: null, ...extra});
const play = (extra = {}) => ({id: 'mum-1', server_id: 1, server_name: 'Home', service_type: 'plex', media_type: 'episode', title: 'Pilot', parent_title: 'A Show', played_at: '2026-12-25T20:00:00Z', poster_url: '/api/activity/history-images/1?s=x', ...extra});
const added = (extra = {}) => ({id: 5, server_id: 1, server_name: 'Home', service_type: 'plex', library_name: 'Films', item_type: 'movie', title: 'New film', year: 2026, added_at: '2026-12-25T20:00:00Z', poster_url: '/api/media/images/5?s=x', ...extra});
const stream = (extra = {}) => ({id: '9', server_id: 1, server_name: 'Home', service_type: 'plex', server_color: '#7c3aed', media_type: 'episode', title: 'Pilot', parent_title: 'Season 1', grandparent_title: 'A Show', year: '2024', paused: false,
  position_ticks: '6000000000', duration_ticks: '24000000000', last_observed_at: '2026-12-26T09:59:58Z', quality: '1080p', transcoding: true, device: 'Living room', poster_url: null, ...extra});
const member = (extra = {}) => ({plan: {id: 3, revision: 1, values: {name: 'VIP'}, servers: []}, status: 'active', started_at: '2026-03-14T00:00:00Z', ends_at: null, access_ends_at: '2026-12-29T12:00:00Z', working: false, access: [], price: null, pay_every: [], next_plan_name: null, by_stripe: false, cancels_at: null, ...extra});
const now = '2026-12-26T10:00:00Z', display = {mode: 'utc', time_format: '24', time_zone: null};

test('Home', async t => {
  const a = await loadFrontend("export * from './src/lib/home';");

  await t.test('answers are checked, and only a web address opens', () => {
    const home = {message: null, access_ends_at: null, servers: [server({extra: 'no'})], recent_plays: [play()], recently_added: [added({summary: 'no'})]};
    assert.equal(a.parseHome(home).servers[0].url, 'https://app.plex.tv/');
    assert.equal('summary' in a.parseHome(home).recently_added[0], false);
    assert.equal('extra' in a.parseHome(home).servers[0], false);
    assert.equal(a.parseHome({...home, servers: [server({url: 'javascript:alert(1)'})]}).servers[0].url, null);
    for (const bad of [{access_ends_at: 'soon'}, {servers: null}, {servers: [server({state: 'other'})]}, {servers: [server({server_id: 0})]}, {recent_plays: [play({poster_url: 'https://elsewhere.test/a.jpg'})]}, {recent_plays: [play({played_at: ''})]}, {recently_added: null}, {message: undefined}, {message: {title: '', text: ''}}, {recently_added: [added({added_at: null})]}, {recently_added: [added({title: ''})]}, {recently_added: [added({poster_url: 'https://elsewhere.test/a.jpg'})]}])
      assert.throws(() => a.parseHome({...home, ...bad}), undefined, JSON.stringify(bad));
  });

  await t.test('web addresses in a message open, and nothing else does', () => {
    const links = text => a.messageParts(text).filter(p => p.url).map(p => p.text);
    const text = 'Join https://chat.example.com/a?b=1. Or (http://example.com)!\nNot javascript:alert(1), https://user:pw@example.com or <b>this</b>';
    assert.deepEqual(links(text), ['https://chat.example.com/a?b=1', 'http://example.com']);
    assert.equal(a.messageParts(text).map(p => p.text).join(''), text);
    assert.deepEqual(a.messageParts('Hello'), [{text: 'Hello', url: null}]);
  });

  await t.test('a stream becomes a card with nothing about the connection', () => {
    const {live, colors} = a.parseWatching({read_at: now, streams: [stream()]}, 5);
    const [session] = live.sessions;
    assert.deepEqual([session.media_title, session.state, session.progress, session.position_seconds, session.observed_age_ms, session.quality_detail, session.player_title], ['Pilot', 'playing', 25, 600, 2000, '1080p · Converted for this device', 'Living room']);
    assert.equal(colors[session.session_key], '#7c3aed');
    assert.equal(live.received_at, 5);
    const odd = a.parseWatching({read_at: now, streams: [stream({position_ticks: null, duration_ticks: null, quality: '', transcoding: false})]}, 5).live.sessions[0];
    assert.deepEqual([odd.position_seconds, odd.duration_seconds, odd.quality_detail], [undefined, undefined, '']);
    for (const bad of [{position_ticks: 5}, {paused: null}, {poster_url: 'http://x.test/a'}]) assert.throws(() => a.parseWatching({read_at: now, streams: [stream(bad)]}, 5));
  });

  await t.test('an episode is listed under its show, a book under its own title', () => {
    assert.deepEqual(a.playTitle(play()), {title: 'A Show', episode: 'Pilot'});
    assert.deepEqual(a.playTitle(play({parent_title: null})), {title: 'Pilot', episode: null});
    assert.deepEqual(a.playTitle(play({service_type: 'audiobookshelf', title: 'A Book', parent_title: 'An Author'})), {title: 'A Book', episode: null});
  });

  await t.test('notices say what needs attention', () => {
    const notices = (home, m = null) => a.homeNotices({message: null, access_ends_at: null, servers: [], recent_plays: [], recently_added: [], ...home}, m, now, display).map(n => [n.kind, n.what ?? n.server?.server_name ?? n.member.plan.values.name, n.days]);
    assert.deepEqual(notices({servers: [server()]}), []);
    assert.deepEqual(notices({servers: [server({state: 'invited', url: null})]}), [['invited', 'Home', undefined]]);
    assert.deepEqual(notices({access_ends_at: '2026-12-31T12:00:00Z'}), [['ending', 'access', 5]]);
    assert.deepEqual(notices({access_ends_at: '2027-01-10T12:00:00Z'}), []);
    assert.deepEqual(notices({access_ends_at: '2026-12-20T12:00:00Z'}), []);
    // One date on the account and its servers is said once.
    assert.deepEqual(notices({access_ends_at: '2026-12-31T12:00:00Z', servers: [server({access_ends_at: '2026-12-31T12:00:00Z'})]}), [['ending', 'access', 5]]);
    assert.deepEqual(notices({servers: [server({access_ends_at: '2026-12-27T12:00:00Z'})]}), [['ending', 'server', 1]]);
    assert.deepEqual(notices({}, member()), [['ending', 'plan', 3]]);
    assert.deepEqual(notices({}, member({status: 'trial'})), [['ending', 'trial', 3]]);
    // A plan that renews or moves on doesn't end anything.
    assert.deepEqual(notices({}, member({by_stripe: true})), []);
    assert.deepEqual(notices({}, member({by_stripe: true, cancels_at: '2026-12-29T12:00:00Z'})), [['ending', 'plan', 3]]);
    assert.deepEqual(notices({}, member({next_plan_name: 'Free'})), []);
    assert.deepEqual(notices({}, member({status: 'payment_due'})), [['unpaid', 'VIP', undefined]]);
    assert.deepEqual(notices({}, member({status: 'lifetime', access_ends_at: null})), []);
  });

  await t.test('the end of access reads as a sentence', () => {
    const text = (days, what = 'access') => a.endingText({kind: 'ending', what, name: 'VIP', at: now, days}, 'December 31, 2026');
    assert.deepEqual(text(5), {title: 'Your access ends in 5 days', text: 'It ends on December 31, 2026. Ask your administrator if you want to stay longer.'});
    assert.equal(text(1).title, 'Your access ends tomorrow');
    assert.equal(text(0, 'trial').title, 'Your free trial of VIP ends today');
  });
});

const channels = t => {
  const Original = globalThis.MessageChannel, open = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); open.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of open) { c.port1.close(); c.port2.close(); } });
};

test('the Home page only has the parts that apply', async t => {
  channels(t);
  t.after(() => { delete globalThis.homeFixture; });
  const m = await loadFrontend(`
import React from 'react'; import {renderToString} from 'react-dom/server';
import {HomePage} from './src/pages/HomePage'; export {parseWatching} from './src/lib/home';
export const render=()=>renderToString(React.createElement(HomePage)).replaceAll('<!-- -->','');`, {mock: {
    filter: s => s === '@tanstack/react-router' || s === '../components' || /contexts\/AuthContext$|^\.\.\/\.\.\/contexts$|hooks\/(useHome|useOwnSubscription|usePlans|useDiscoverFeature|useRequests|useIssues|useIssueWhere|useAccountDisplay|useStripePage)$/.test(s),
    module: s => s === '@tanstack/react-router' ? `import React from 'react'; export const Link=({children,to,params,search,...p})=>React.createElement('a',{...p,href:to},children); export const useNavigate=()=>()=>{}; export const useParams=()=>({}); export const useSearch=()=>({}); export const useLocation=()=>({pathname:'/home'}); export const Navigate=()=>null;`
      : s === '../components' ? "import React from 'react'; export const PageHeader=({title,actions})=>React.createElement('div',null,React.createElement('h1',null,title),actions);"
      : s === '../../contexts' ? 'export const useAlerts=()=>({success(){},error(){}});'
      : /AuthContext$/.test(s) ? "const f=()=>globalThis.homeFixture; export const useAuth=()=>({user:{uuid:'u',username:'kim'},isAdministrator:f().admin,hasAnyPermission:()=>f().issues,hasPermission:p=>f().admin||(f().held??[]).includes(p)});"
      : /useHome$/.test(s) ? 'export const useHome=()=>globalThis.homeFixture.home;'
      : /useOwnSubscription$/.test(s) ? 'export const useOwnSubscription=on=>({data:on?{member:globalThis.homeFixture.member}:undefined,mutate:async()=>{}});'
      : /usePlans$/.test(s) ? 'export const useSubscriptionsFeature=()=>globalThis.homeFixture.subscriptions; export const usePlans=()=>({}); export const usePlanServers=()=>({});'
      : /useDiscoverFeature$/.test(s) ? 'export const useDiscoverFeature=()=>({discover:globalThis.homeFixture.discover});'
      : /useRequests$/.test(s) ? 'export const useMyRequests=()=>({requests:globalThis.homeFixture.requests}); export const useRefreshRequests=()=>()=>{}; export const useRequestCacheKey=()=>()=>null; export const readRequestData=()=>null;'
      : /useIssues$/.test(s) ? 'export const useIssueList=()=>({issues:globalThis.homeFixture.reported}); export const useRefreshIssues=()=>()=>{};'
      : /useIssueWhere$/.test(s) ? "export const useIssueWhere=()=>'';"
      : /useStripePage$/.test(s) ? 'export const useStripePage=()=>({busy:false,open(){}});'
      : "export const useAccountDisplay=()=>({current:{display:{mode:'utc',time_format:'24',time_zone:null}},timeZone:'UTC',formatTimestamp:v=>'on '+String(v).slice(0,10),formatRelative:()=>'2 days ago'});",
  }});
  const {live, colors} = m.parseWatching({read_at: now, streams: [stream()]}, 5);
  const home = (extra = {}) => ({home: {message: null, access_ends_at: null, servers: [], recent_plays: [], recently_added: []}, loading: false, retry() {}, streams: [], colors: {}, ...extra});
  const show = fixture => { globalThis.homeFixture = {admin: false, issues: false, subscriptions: false, discover: false, member: null, requests: [], reported: [], home: home(), ...fixture}; return m.render(); };
  const headings = html => [...html.matchAll(/<h2[^>]*>([^<]*)/g)].map(x => x[1]);
  const request = {id: 1, media_type: 'movie', tmdb_id: 5, album_id: null, artist: null, title: 'A film', year: 2024, poster_url: null, seasons: [], is_4k: false, status: 'pending', download_stage: null, download: null, decline_reason: null, mine: true, following: false, followers: 0, created_at: now, updated_at: now};
  const full = {home: home({home: {message: null, access_ends_at: null, servers: [server(), server({server_id: 2, server_name: 'Comics', service_type: 'kavita', url: null}), server({server_id: 3, server_name: 'Nights', service_type: 'tofa', state: 'invited', url: null, username: ''})], recent_plays: [play()], recently_added: [added({summary: 'no'})]}, streams: live.sessions, colors})};

  const empty = show({});
  assert.deepEqual(headings(empty), []);
  assert.match(empty, /Welcome kim/);

  const all = show({...full, subscriptions: true, member: member({price: {amount: 500, currency: 'USD', every: 'month'}, status: 'payment_due', pay_every: ['month'], plan: {id: 3, revision: 1, servers: [], values: {name: 'VIP', price: {amount: 500, currency: 'USD', every: 'month'}, year_amount: null, length_days: null}}}), discover: true, requests: [1, 2, 3, 4].map(id => ({...request, id}))});
  assert.deepEqual(headings(all), ['Watching now', 'Your membership', 'Your servers', 'Recent requests', 'Recently added', 'Recently watched']);
  assert.match(all, /Your VIP plan isn’t paid/);
  assert.match(all, /Pay \$5 now/);
  assert.match(all, /Accept your invitation to Nights/);
  assert.match(all, /href="https:\/\/app\.plex\.tv"[^>]*aria-label="Open Home in Plex"/);
  assert.equal(all.match(/aria-label="Open /g).length, 1, 'a server without an address has no button');
  assert.equal(all.match(/A film/g).length / show({...full, discover: true, requests: [request]}).match(/A film/g).length, 3, 'only the latest three requests');
  assert.doesNotMatch(all, /Cancel request|Terminate|history"/);

  // Everyone reads the message; only administrators can write it.
  const told = extra => show({home: home({home: {message: {title: 'Maintenance', text: 'Off on <Saturday>\nSee https://status.example.com.'}, access_ends_at: null, servers: [], recent_plays: [], recently_added: []}}), ...extra});
  assert.match(told({}), /Maintenance.*Off on &lt;Saturday&gt;\nSee <a href="https:\/\/status\.example\.com\/" target="_blank" rel="noopener noreferrer"/s);
  assert.doesNotMatch(told({}), /Edit message|Add a message/);
  assert.match(told({admin: true}), /Edit message/);
  assert.match(show({admin: true}), /Add a message/);
  assert.doesNotMatch(empty, /Add a message/);

  // Requests and issues aren't read while they are off.
  assert.deepEqual(headings(show({...full, requests: [request], member: member()})), ['Watching now', 'Your servers', 'Recently added', 'Recently watched']);
  assert.match(show({...full, admin: true}), /See all/);
  assert.match(show({...full, held: ['view_users', 'view_history']}), /See all/);
  assert.doesNotMatch(show({...full, held: ['view_history']}), /See all/);
  assert.match(show({home: home({home: undefined, error: Error('Offline')})}), /Failed to load your page.*Offline.*Retry/s);
});

test('the sidebar shows the app name from settings', () => {
  const sidebar = readFileSync(new URL('../frontend/src/components/layout/AppSidebar.tsx', import.meta.url), 'utf8');
  assert.match(sidebar, /\{appName\}/);
  assert.doesNotMatch(sidebar, /Admin Dashboard|Media User Manager/);
});

test('a plan’s Invite someone button opens a new invite with the plan chosen', async t => {
  const {appLinks} = await loadFrontend("export * from './src/router/appLinks';");
  assert.deepEqual(appLinks.inviteToPlan(3), {to: '/admin/invites', search: {plan: 3}});
  const page = readFileSync(new URL('../frontend/src/pages/InvitesPage.tsx', import.meta.url), 'utf8');
  assert.match(page, /openCreateModal\(\[id\]\)/);
});
