import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';
const avatarMock = `export const AvatarName=p=>p.children??p.name;export const AccountAvatar=()=>'';`;

const loadLib = () => loadFrontend("export * from './src/lib/serviceSignIn'");
const server = (extra = {}) => ({ id: 7, name: 'Living Room', type: 'jellyfin', ...extra });

// render flattens a React element tree into text, calling function components.
const renderer = `export function render(e){if(e==null||e===false||e===true)return '';if(typeof e!=='object')return String(e);if(Array.isArray(e))return e.map(render).join('');if(typeof e.type==='function')return render(e.type(e.props));const p=e.props??{};return '<'+e.type+(p.id?' id='+p.id:'')+(p.disabled?' disabled':'')+'>'+render(p.children)+'</'+e.type+'>';}`;
const uiMock = `export const Card='div',CardContent='div',CardHeader='div',CardTitle='div',CardDescription='div',Input='input',Label='label',Button='button',Checkbox='input',Separator='hr',Alert='div',AlertDescription='div',ResponsiveDialog='div',FontAwesomeIcon='i',Spinner='i',Select='div',SelectContent='div',SelectItem='div',SelectTrigger='div',SelectValue='span',Switch='input';`;

test('sign-in answers are checked before use', async () => {
  const { parseSignInMethods, parseServiceLinks, parseSignInSettings } = await loadLib();
  assert.deepEqual(parseSignInMethods({ service_sign_in: true, plex: true, tofa: false, servers: [server()] }), { serviceSignIn: true, plex: true, servers: [server()] });
  for (const bad of [
    null, { service_sign_in: 'yes', plex: false, tofa: false, servers: [] },
    { service_sign_in: true, plex: false, tofa: false, servers: [server({ type: 'tofa' })] },
    { service_sign_in: true, plex: false, tofa: false, servers: [server({ type: 'plex' })] },
    { service_sign_in: true, plex: false, tofa: false, servers: [server(), server()] },
    { service_sign_in: true, plex: false, tofa: false, servers: [server({ id: 0 })] },
    { service_sign_in: false, plex: false, tofa: false, servers: [server()] },
  ]) assert.throws(() => parseSignInMethods(bad), /Unexpected/, JSON.stringify(bad));
  // A linked Plex account signs in with the media server switch off.
  assert.deepEqual(parseSignInMethods({ service_sign_in: false, plex: true, tofa: false, servers: [] }), { serviceSignIn: false, plex: true, servers: [] });
  for (const type of ['komga', 'romm']) assert.equal(parseSignInMethods({ service_sign_in: true, plex: false, tofa: false, servers: [server({ type })] }).servers[0].type, type);
  const link = { service_uuid: '0b0b0b0b-0000-4000-8000-000000000001', server_id: 7, server_name: 'Living Room', server_type: 'jellyfin', username: 'alice', can_unlink: false };
  assert.equal(parseServiceLinks({ links: [link], servers: [], service_sign_in: true }).links[0].canUnlink, false);
  const linkServers = [{id: 8, name:'Plex++', type:'plex', color:'#123456'}, {id:9, name:'Tofa++', type:'tofa', color:'#2dd4bf'}];
  assert.deepEqual(parseServiceLinks({ links: [], servers: linkServers, service_sign_in: false }).servers, linkServers);
  assert.throws(() => parseServiceLinks({ links: [{ ...link, can_unlink: 'no' }], servers: [], service_sign_in: true }), /Unexpected/);
  assert.throws(() => parseServiceLinks({ links: [{ ...link, service_uuid: '../x' }], servers: [], service_sign_in: true }), /Unexpected/);
  assert.deepEqual(parseSignInSettings({ service_sign_in: true, service_sign_in_admins: false, passwordless_accounts: 3, passwordless_admins: 0, authenticator_required_for: 'nobody', authenticators_missing: { administrators: 1, admin_roles: 2, everyone: 9 }, own_authenticator: false }), { serviceSignIn: true, serviceSignInAdmins: false, passwordlessAccounts: 3, passwordlessAdmins: 0, authenticatorRequiredFor: 'nobody', authenticatorsMissing: { administrators: 1, admin_roles: 2, everyone: 9 }, ownAuthenticator: false });
  assert.throws(() => parseSignInSettings({ service_sign_in: true, service_sign_in_admins: false, passwordless_accounts: -1, passwordless_admins: 0, authenticator_required_for: 'nobody', authenticators_missing: { administrators: 1, admin_roles: 2, everyone: 9 }, own_authenticator: false }), /Unexpected/);
});

test('the accounts behind a sign-in warning are checked before use', async () => {
  const { parsePasswordlessAccounts } = await loadLib();
  const row = (extra = {}) => ({ uuid: 'u-1', username: 'reader', email: null, is_admin: false, avatar_url: null, servers: [{ name: 'Jelly++', service_type: 'jellyfin' }], ...extra });
  assert.deepEqual(parsePasswordlessAccounts({ accounts: [row(), row({ uuid: 'u-2', is_admin: true, email: 'a@example.test', avatar_url: '/api/service-avatars/7?s=a&e=1&g=b', servers: [] })] }), [
    { uuid: 'u-1', username: 'reader', email: null, isAdmin: false, avatarUrl: null, servers: [{ name: 'Jelly++', serviceType: 'jellyfin' }] },
    { uuid: 'u-2', username: 'reader', email: 'a@example.test', isAdmin: true, avatarUrl: '/api/service-avatars/7?s=a&e=1&g=b', servers: [] },
  ]);
  for (const bad of [row({ uuid: '' }), row({ is_admin: 'no' }), row({ avatar_url: 'https://example.test/a.png' }), row({ servers: [{ name: 1 }] })]) {
    assert.throws(() => parsePasswordlessAccounts({ accounts: [bad] }), /Unexpected/);
  }
  assert.throws(() => parsePasswordlessAccounts({ accounts: [row(), row()] }), /Unexpected/);
});

test('Komga sign-in asks for an email address', async () => {
  const m = await loginPage();
  globalThis.__login = { events: [], target: '7', methods: { serviceSignIn: true, plex: false, servers: [{ id: 7, name: 'Comics', type: 'komga' }] } };
  const field = find(m.Login(), e => e.props?.id === 'username');
  assert.equal(field.props.placeholder, 'Email');
  delete globalThis.__login;
});

test('a media server sign-in posts to the server sign-in route only', async t => {
  const before = globalThis.fetch, beforeWindow = globalThis.window;
  t.after(() => { globalThis.fetch = before; globalThis.window = beforeWindow; });
  globalThis.window = { location: { origin: 'https://mum.example' }, sessionStorage: { setItem() {} } };
  const calls = [];
  globalThis.fetch = async (request) => {
    calls.push({ url: new URL(request.url).pathname, method: request.method, body: await request.text() });
    return new Response(JSON.stringify({ data: { access_token: 'T'.repeat(43) } }), { status: 200, headers: { 'Content-Type': 'application/json' } });
  };
  const { serviceSignIn, saveSignInSettings } = await loadLib();
  assert.deepEqual(await serviceSignIn(7, 'alice', 'secret', true), { status: 'signed_in', accessToken: 'T'.repeat(43) });
  assert.deepEqual(calls[0], { url: '/api/auth/service', method: 'POST', body: JSON.stringify({ server_id: 7, username: 'alice', password: 'secret', remember: true }) });
  globalThis.fetch = async () => new Response(JSON.stringify({ data: { access_token: 'short' } }), { status: 200 });
  await assert.rejects(serviceSignIn(7, 'alice', 'secret', false), /access token/);
  // An account with an authenticator app has to enter its code first.
  globalThis.fetch = async () => new Response(JSON.stringify({ data: { code_required: true, code_expires_at: '2026-12-28T10:00:00Z' } }), { status: 200 });
  assert.deepEqual(await serviceSignIn(7, 'alice', 'secret', false), { status: 'code_required' });
  // Turning the main switch off always turns the administrator switch off.
  globalThis.fetch = async (request) => { calls.push({ body: await request.text() }); return new Response(JSON.stringify({ data: { service_sign_in: false, service_sign_in_admins: false, passwordless_accounts: 0, passwordless_admins: 0, authenticator_required_for: 'nobody', authenticators_missing: { administrators: 1, admin_roles: 2, everyone: 9 }, own_authenticator: false } }), { status: 200 }); };
  await saveSignInSettings(false, true, 'nobody');
  assert.equal(calls.at(-1).body, JSON.stringify({ service_sign_in: false, service_sign_in_admins: true, authenticator_required_for: 'nobody' }));
});

async function loginPage() {
  return loadFrontend(`export {default as Login} from './src/pages/LoginPage';`, { mock: { filter: s => s === 'react' || /components\/(SetUpAtSignIn|SignInCode|SignInWithPhone)|hooks\/useSignInApproval|store\/mediaQueryStore|components\/ui|@fortawesome\/react-fontawesome|lib\/plexSignIn|lib\/tofaSignIn|lib\/serviceSignIn|hooks\/useSignInMethods|config\/mediaServiceMetadata|hooks\/useSession|util\/tokenStore|util\/apiClient|@tanstack\/react-router/.test(s), module: s => {
    if (s.includes('SignInCode')) return `export const SignInCode='section';`; if (s.includes('SetUpAtSignIn')) return `export const SetUpAtSignIn='section';`; if (s.includes('SignInWithPhone')) return `export const SignInWithPhone=()=>null,ApprovalNumber=()=>null;`; if (s.includes('useSignInApproval')) return `export const useSignInApproval=()=>({approval:{phase:'off'},askAgain(){}});`; if (s.includes('mediaQueryStore')) return `export const useMediaQuery=()=>false;`;
    if (/components\/ui|@fortawesome\/react-fontawesome/.test(s)) return uiMock;
    if (s === 'react') return `export const useState=v=>[v==='mum'?(globalThis.__login.target??v):v,()=>{}];export const useRef=v=>({current:v});export const useEffect=()=>{};export default {};`;
    if (s.includes('mediaServiceMetadata')) return `export const getServiceIcon=t=>'icon:'+t;export const getServiceMeta=t=>({label:{jellyfin:'Jellyfin',emby:'Emby'}[t]??t});`;
    if (s.includes('useSignInMethods')) return `export const useSignInMethods=()=>globalThis.__login.methods;`;
    if (s.includes('serviceSignIn')) return `export const serviceSignIn=async(id,u,p,r)=>{globalThis.__login.events.push('service:'+id+':'+u+':'+r);return globalThis.__login.service??{status:'signed_in',accessToken:'fixture'}};export const startQuickConnect=async(id,r)=>{globalThis.__login.events.push('qc-start:'+id+':'+r);return {id:'0b0b0b0b-0000-4000-8000-000000000001',code:'123456',expiresAt:new Date(Date.now()+60000).toISOString()}};export const checkQuickConnect=async()=>{globalThis.__login.events.push('qc-check');return globalThis.__login.qc.shift()??{status:'pending'}};`;
    if (s.includes('tofaSignIn')) return `export const startTofaSignIn=async(r)=>{globalThis.__login.events.push('tofa-start:'+r);return {id:'0b0b0b0b-0000-4000-8000-000000000001',code:'ABCD',verificationUrl:'https://app.tofa.tv/link',expiresAt:new Date(Date.now()+60000).toISOString(),interval:1}};export const checkTofaSignIn=async()=>{globalThis.__login.events.push('tofa-check');return globalThis.__login.tofa.shift()};export const cancelTofaSignIn=async()=>{};`;
    if (s.includes('plexSignIn')) return `export const startPlexSignIn=async()=>({});export const checkPlexSignIn=async()=>({});`;
    if (s.includes('useSession')) return `import {getAuthSnapshot} from '@/store/authStore';export async function readFreshSession(c){globalThis.__login.events.push('fresh');c?.(getAuthSnapshot());return {user:{has_admin_access:false}}};export const useSession=()=>({session:null});`;
    if (s.includes('tokenStore')) return `export const setAccessToken=()=>globalThis.__login.events.push('token');`;
    if (s.includes('apiClient')) return `export class ApiError extends Error{};export const requestJson=async(path)=>{globalThis.__login.events.push(path);return {data:globalThis.__login.answer??{access_token:'f'.repeat(43)}}};`;
    return `export const useNavigate=()=>p=>globalThis.__login.events.push(p);export const useLocation=()=>({state:{}});export const useSearch=()=>({});`;
  } } });
}

const find = (e, p) => { if (!e || typeof e !== 'object') return null; if (p(e)) return e; for (const c of [e.props?.children].flat(Infinity)) { const f = find(c, p); if (f) return f; } return null; };

test('the login page sends a server choice to that server and a MUM choice to the password route', async () => {
  const m = await loginPage();
  const methods = { serviceSignIn: true, plex: false, servers: [{ id: 7, name: 'Living Room', type: 'jellyfin' }] };
  for (const [target, first] of [['7', 'service:7::false'], ['mum', '/api/auth/login'], ['9', '/api/auth/login']]) {
    globalThis.__login = { events: [], methods, target };
    await find(m.Login(), e => e.type === 'form').props.onSubmit({ preventDefault() {} });
    assert.deepEqual(globalThis.__login.events.slice(0, 3), [first, 'token', 'fresh'], target);
  }
  delete globalThis.__login;
});

test('an account with an authenticator app is not signed in before its code', async t => {
  const m = await loginPage();
  const timer = globalThis.setTimeout;
  globalThis.setTimeout = f => { f(); return 0; };
  t.after(() => { globalThis.setTimeout = timer; delete globalThis.__login; });
  const methods = { serviceSignIn: true, plex: false, tofa: true, servers: [{ id: 7, name: 'Living Room', type: 'jellyfin' }] };
  const held = { status: 'code_required' };
  const cases = [
    [{ target: 'mum', answer: { code_required: true, code_expires_at: '2026-12-28T10:00:00Z' } }, page => find(page, e => e.type === 'form').props.onSubmit({ preventDefault() {} })],
    [{ target: '7', service: held }, page => find(page, e => e.type === 'form').props.onSubmit({ preventDefault() {} })],
    [{ target: '7', qc: [held] }, page => find(page, e => e.props?.onClick?.name === 'handleQuickConnect').props.onClick()],
    [{ target: 'tofa', tofa: [held] }, page => find(page, e => e.props?.onClick?.name === 'handleTofa').props.onClick()],
  ];
  for (const [state, start] of cases) {
    globalThis.__login = { events: [], methods, ...state };
    await start(m.Login());
    assert.equal(globalThis.__login.events.length > 0, true);
    assert.equal(globalThis.__login.events.some(e => e === 'token' || e === 'fresh' || e?.href), false, JSON.stringify(state));
  }
});

test('the login page names each server with its icon, nickname and type', async () => {
  const m = await loginPage();
  const text = e => e == null || typeof e === 'boolean' ? '' : typeof e !== 'object' ? String(e) : Array.isArray(e) ? e.map(text).join('') : text(e.props?.children);
  globalThis.__login = { events: [], methods: { serviceSignIn: true, plex: false, servers: [{ id: 7, name: 'Jelly++', type: 'jellyfin' }, { id: 8, name: 'Den', type: 'emby' }] } };
  const page = m.Login();
  assert.equal(text(find(page, e => e.props?.htmlFor === 'sign-in-target')), 'Sign in using');
  const option = id => text(find(page, e => e.props?.value === id && e.type === 'div' && !e.props?.onValueChange));
  assert.equal(option('7'), 'icon:jellyfinJelly++ (Jellyfin)');
  assert.equal(option('8'), 'icon:embyDen (Emby)');
  assert.equal(option('mum'), 'MUM account');
  delete globalThis.__login;
});

test('Quick Connect is offered on Jellyfin and signs in once the code is approved', async t => {
  const m = await loginPage();
  const timer = globalThis.setTimeout;
  globalThis.setTimeout = f => { f(); return 0; };
  t.after(() => { globalThis.setTimeout = timer; delete globalThis.__login; });
  const quickButton = page => find(page, e => e.props?.onClick?.name === 'handleQuickConnect');
  const servers = [{ id: 7, name: 'Jelly++', type: 'jellyfin' }, { id: 8, name: 'Den', type: 'emby' }];
  for (const [target, offered] of [['7', true], ['8', false], ['mum', false]]) {
    globalThis.__login = { events: [], qc: [], target, methods: { serviceSignIn: true, plex: false, servers } };
    assert.equal(Boolean(quickButton(m.Login())), offered, target);
  }
  globalThis.__login = { events: [], qc: [{ status: 'pending' }, { status: 'signed_in', accessToken: 'T'.repeat(43) }], target: '7', methods: { serviceSignIn: true, plex: false, servers } };
  await quickButton(m.Login()).props.onClick();
  assert.deepEqual(globalThis.__login.events.slice(0, 5), ['qc-start:7:false', 'qc-check', 'qc-check', 'token', 'fresh']);
  assert.equal(globalThis.__login.events[5]?.replace, true, 'navigates after the approved sign-in');
});

test('Quick Connect answers are checked before use', async t => {
  const before = globalThis.fetch, beforeWindow = globalThis.window;
  t.after(() => { globalThis.fetch = before; globalThis.window = beforeWindow; });
  globalThis.window = { location: { origin: 'https://mum.example' }, sessionStorage: { setItem() {} } };
  const id = '0b0b0b0b-0000-4000-8000-000000000001';
  const calls = [];
  let answer;
  globalThis.fetch = async (request) => {
    calls.push({ url: new URL(request.url).pathname, body: await request.text() });
    return new Response(JSON.stringify({ data: answer }), { status: 200, headers: { 'Content-Type': 'application/json' } });
  };
  const { startQuickConnect, checkQuickConnect } = await loadLib();
  answer = { id, status: 'pending', code: '123456', expires_at: '2026-11-14T00:10:00Z' };
  assert.deepEqual(await startQuickConnect(7, true), { id, code: '123456', expiresAt: '2026-11-14T00:10:00Z' });
  assert.deepEqual(calls[0], { url: '/api/auth/quick-connect', body: JSON.stringify({ server_id: 7, remember: true }) });
  for (const bad of [{ ...answer, code: '<b>1</b>' }, { ...answer, id: '../x' }, { ...answer, status: 'signed_in' }, { ...answer, expires_at: 'soon' }]) {
    answer = bad;
    await assert.rejects(startQuickConnect(7, false), /unexpected/, JSON.stringify(bad));
  }
  answer = { id, status: 'pending' };
  assert.deepEqual(await checkQuickConnect(id), { status: 'pending' });
  assert.equal(calls.at(-1).url, `/api/auth/quick-connect/${id}/poll`);
  answer = { id, status: 'signed_in', access_token: 'T'.repeat(43) };
  assert.deepEqual(await checkQuickConnect(id), { status: 'signed_in', accessToken: 'T'.repeat(43) });
  answer = { id, status: 'code_required', code_required: true, code_expires_at: '2026-11-14T00:10:00Z' };
  assert.deepEqual(await checkQuickConnect(id), { status: 'code_required' });
  answer = { id: '0b0b0b0b-0000-4000-8000-000000000002', status: 'pending' };
  await assert.rejects(checkQuickConnect(id), /unexpected/, 'an answer for another attempt');
  await assert.rejects(checkQuickConnect('../x'), /Invalid/);
});

test('the login page offers only the sign-in methods that are on', async () => {
  const m = await loginPage();
  const plexButton = page => find(page, e => e.props?.onClick?.name === 'handlePlexSSO');
  const picker = page => find(page, e => e.props?.id === 'sign-in-target');
  const field = (page, id) => find(page, e => e.props?.id === id);
  const option = (page, value) => find(page, e => e.props?.value === value && !e.props?.onValueChange);
  globalThis.__login = { events: [], methods: { serviceSignIn: false, plex: false, servers: [] } };
  let page = m.Login();
  assert.equal(plexButton(page), null);
  assert.equal(picker(page), null);
  // Plex is a choice in the picker; its button shows only once it is chosen.
  globalThis.__login.methods = { serviceSignIn: true, plex: true, servers: [{ id: 7, name: 'Living Room', type: 'jellyfin' }] };
  page = m.Login();
  assert.ok(option(page, 'plex'));
  assert.equal(plexButton(page), null, 'Plex button shown before Plex is chosen');
  assert.ok(field(page, 'username') && field(page, 'password'));
  globalThis.__login.target = 'plex';
  page = m.Login();
  assert.ok(plexButton(page));
  assert.equal(field(page, 'username'), null, 'Plex never asks for a password here');
  assert.equal(field(page, 'password'), null);
  assert.equal(find(page, e => e.props?.type === 'submit'), null);
  assert.ok(field(page, 'remember'), 'remember this device applies to Plex too');
  // A linked Plex account works with the media server switch off.
  globalThis.__login = { events: [], target: 'plex', methods: { serviceSignIn: false, plex: true, servers: [] } };
  page = m.Login();
  assert.ok(picker(page) && plexButton(page));
  globalThis.__login = { events: [], target: 'plex', methods: { serviceSignIn: true, plex: false, servers: [{ id: 7, name: 'Living Room', type: 'jellyfin' }] } };
  page = m.Login();
  assert.equal(option(page, 'plex'), null);
  assert.equal(plexButton(page), null, 'no Plex button while Plex is off');
  assert.ok(field(page, 'password'));
  delete globalThis.__login;
});

test('the login page offers Discord only while it is on, and never asks for a password with it', async () => {
  const m = await loginPage();
  const discordButton = page => find(page, e => e.props?.onClick?.name === 'handleDiscord');
  const option = (page, value) => find(page, e => e.props?.value === value && !e.props?.onValueChange);
  globalThis.__login = { events: [], methods: { serviceSignIn: false, plex: false, servers: [] } };
  let page = m.Login();
  assert.equal(option(page, 'discord'), null);
  assert.equal(discordButton(page), null);
  globalThis.__login.methods = { serviceSignIn: false, plex: false, servers: [], discord: true };
  page = m.Login();
  assert.ok(option(page, 'discord') && find(page, e => e.props?.id === 'sign-in-target'));
  assert.equal(discordButton(page), null, 'Discord button shown before Discord is chosen');
  globalThis.__login.target = 'discord';
  page = m.Login();
  assert.ok(discordButton(page));
  assert.equal(find(page, e => e.props?.id === 'password'), null);
  assert.equal(find(page, e => e.props?.type === 'submit'), null);
  delete globalThis.__login;
});

test('the settings explain the administrator choice and warn before locking accounts out', async () => {
  // The warnings hold their own dialog state; React is stubbed so the flat renderer can call them.
  const react = `export const useState=v=>[v,()=>{}];export const useEffect=()=>{};export const useCallback=f=>f;`;
  const m = await loadFrontend(`export {SignInSettingsFields} from './src/components/settings/SignInSettingsCard';${renderer}`, { mock: { filter: s => s === 'react' || /components\/ui|ui\/|@fortawesome\/react-fontawesome|contexts|lib\/serviceSignIn|@tanstack\/react-router|users\/UserAvatar|common\/Badge|mediaServiceMetadata|router\/appLinks/.test(s),
    module: s => s === 'react' ? react : /contexts/.test(s) ? `export const useAlerts=()=>({});export const useAuth=()=>({isAdministrator:true});` : /serviceSignIn/.test(s) ? `export const getSignInSettings=async()=>({});export const saveSignInSettings=async()=>({});export const getPasswordlessAccounts=async()=>[];` :
      /react-router/.test(s) ? `export const Link=p=>p.children;` : /UserAvatar/.test(s) ? `export const UserAvatar=()=>'';` : /common\/Badge/.test(s) ? `export const Badge=p=>p.children;` : /mediaServiceMetadata/.test(s) ? `export const getServiceIcon=()=>null,getServicePalette=()=>({});` : /appLinks/.test(s) ? `export const appLinks={user:uuid=>({to:uuid})};` : uiMock } });
  const saved = { serviceSignIn: true, serviceSignInAdmins: true, passwordlessAccounts: 3, passwordlessAdmins: 1 };
  const html = (value, isAdministrator = true) => m.render(m.SignInSettingsFields({ value: { authenticatorFor: 'nobody', ...value }, saved, disabled: false, isAdministrator, onChange() {} }));
  const on = html({ serviceSignIn: true, admins: true });
  assert.match(on, /This includes the owner/);
  assert.match(on, /signs in as a regular user/);
  assert.match(on, /stolen media server login is then enough to manage MUM/);
  assert.match(html({ serviceSignIn: true, admins: true, authenticatorFor: 'administrators' }), /stolen media server login/);
  for (const authenticatorFor of ['admin_roles', 'everyone']) assert.doesNotMatch(html({ serviceSignIn: true, admins: true, authenticatorFor }), /stolen media server login/);
  assert.doesNotMatch(on, /will not be able to sign in/);
  assert.match(html({ serviceSignIn: false, admins: false }), /3 accounts have no MUM password/);
  assert.match(html({ serviceSignIn: true, admins: false }), /1 person with an admin role has no MUM password and will have no admin access/);
  assert.match(html({ serviceSignIn: true, admins: true }, false), /<input id=service_sign_in_admins disabled>/);
  assert.match(html({ serviceSignIn: true, admins: true }, false), /Only the owner and administrators can change this/);
  // Each warning offers the list of the accounts it counts.
  assert.match(html({ serviceSignIn: false, admins: false }), /<button>View accounts<\/button>/);
  // The switches stand alone: administrators can be allowed while users aren't.
  const adminsOnly = html({ serviceSignIn: false, admins: true });
  assert.doesNotMatch(adminsOnly, /<input id=service_sign_in_admins disabled>/);
  assert.match(adminsOnly, /3 accounts have no MUM password/);
  assert.doesNotMatch(adminsOnly, /admin role has no MUM password/);
});

test('linked accounts on their servers are managed by admins and offer no unlink', async () => {
  const m = await loadFrontend(`export {ServiceLinksList} from './src/components/users/ServiceLinksCard';${renderer}`, { mock: { filter: s => /AccountAvatar|components\/ui|ui\/|contexts|lib\/serviceSignIn|util\/apiClient/.test(s), module: s => /AccountAvatar/.test(s) ? avatarMock : /contexts/.test(s) ? `export const useAlerts=()=>({});` : /serviceSignIn/.test(s) ? `export const getServiceLinks=async()=>({});export const linkServiceAccount=async()=>{};export const unlinkServiceAccount=async()=>{};` : /apiClient/.test(s) ? `export class ApiError extends Error{}; export const requestJson=async()=>({});` : uiMock } });
  const link = (canUnlink, name) => ({ serviceUuid: name + '-0000-4000-8000-000000000000', serverId: 7, serverName: name, serverType: 'jellyfin', username: 'alice', canUnlink });
  const only = m.render(m.ServiceLinksList({ links: [link(false, 'Living Room')], busy: false, onUnlink() {} }));
  assert.doesNotMatch(only, /<button>Unlink/);
  assert.match(only, /Managed by your server's admins/);
  const two = m.render(m.ServiceLinksList({ links: [link(true, 'Living Room'), link(true, 'Bedroom')], busy: false, onUnlink() {} }));
  assert.equal(two.match(/<button>Unlink<\/button>/g)?.length, 2);
  assert.match(m.render(m.ServiceLinksList({ links: [], busy: false, onUnlink() {} })), /No media server accounts/);
});

test("a service account's profile lists every account owned by the same MUM profile, marking the one viewed", async () => {
  const header = `export const SettingHeader=({title,summary,action})=>({type:'section',props:{children:[title,'|',summary,'|',action]}});export const SettingIcon=p=>p.children;export const ServiceSettingIcon=()=>null;`;
  const m = await loadFrontend(`export {ServiceAccountsCard} from './src/components/users/ServiceAccountsCard';${renderer}`, { mock: { filter: s => /AccountAvatar|@tanstack\/react-router|components\/ui|ui\/|@fortawesome|AccountSettings|config\/mediaServiceMetadata/.test(s), module: s => /AccountAvatar/.test(s) ? avatarMock : /react-router/.test(s) ? `export const Link=p=>p.children;` :
    /AccountSettings/.test(s) ? header : /mediaServiceMetadata/.test(s) ? `export const getServiceMeta=t=>({label:t==='plex'?'Plex':'Jellyfin'});` : /@fortawesome/.test(s) ? `export const FontAwesomeIcon='i';export const faServer={};export const faArrowRight={};` : uiMock } });
  const accounts = [
    { uuid: 'jellyfin-1', service_type: 'jellyfin', server_name: 'Living Room', external_username: 'AllBass' },
    { uuid: 'plex-1', service_type: 'plex', server_name: 'Main', external_username: 'AllGas' },
  ];
  const html = m.render(m.ServiceAccountsCard({ accounts, currentUuid: 'jellyfin-1' }));
  assert.match(html, /AllBass.*This account/);
  assert.match(html, /AllGas/);
  assert.match(html, /Plex • Main/);
  assert.equal((html.match(/This account/g) ?? []).length, 1);
  assert.doesNotMatch(html, /Unlink/, 'the other accounts are changed from their owner profile');
  assert.match(html, /2 linked/);
});

test('Tofa sign-in validates its challenge and polls the same attempt', async t => {
  const before = globalThis.fetch, beforeWindow = globalThis.window;
  t.after(() => { globalThis.fetch = before; globalThis.window = beforeWindow; });
  globalThis.window = { location: { origin: 'https://mum.example' }, sessionStorage: { setItem() {} } };
  const id = '0b0b0b0b-0000-4000-8000-000000000001';
  let answer = { id, status: 'pending', user_code: 'ABCD-1234', verification_uri: 'https://app.tofa.tv/link', expires_at: '2026-12-01T00:00:00Z', interval: 5 };
  const calls = [];
  globalThis.fetch = async request => { calls.push({ path: new URL(request.url).pathname, body: await request.text() }); return new Response(JSON.stringify({data: answer}), {status: 200}); };
  const { startTofaSignIn, checkTofaSignIn, checkTofaLink } = await loadFrontend("export * from './src/lib/tofaSignIn'");
  assert.deepEqual(await startTofaSignIn(true), {id, code: 'ABCD-1234', verificationUrl: 'https://app.tofa.tv/link', expiresAt: answer.expires_at, interval: 5});
  assert.deepEqual(calls[0], {path: '/api/auth/tofa', body: '{"remember":true}'});
  await startTofaSignIn(false, true);
  assert.deepEqual(calls.at(-1), {path: '/api/auth/tofa', body: '{"link":true}'});
  for (const url of ['https://app.tofa.tv/link?token=x', 'https://app.tofa.tv/link#x', 'https://evil.example/link']) {
    const saved = answer; answer = {...answer, verification_uri: url}; await assert.rejects(startTofaSignIn(false), /unexpected/i); answer = saved;
  }
  answer = {id, status: 'signed_in', access_token: 'T'.repeat(43)};
  assert.deepEqual(await checkTofaSignIn(id), {status: 'signed_in', accessToken: 'T'.repeat(43)});
  assert.deepEqual(calls.at(-1), {path: `/api/auth/tofa/${id}/poll`, body: '{}'});
  answer = {id, status:'linked'}; assert.equal(await checkTofaLink(id), 'linked');
  await assert.rejects(checkTofaSignIn(id), /unexpected/i);
  answer = {...answer, id: 'another'}; await assert.rejects(checkTofaSignIn(id), /unexpected/i);
});

test('Tofa appears only when enabled', async () => {
  const {parseSignInMethods} = await loadLib();
  assert.equal(parseSignInMethods({service_sign_in:true, plex:false, tofa:true, servers:[]}).tofa, true);
  assert.throws(() => parseSignInMethods({service_sign_in:false, plex:false, tofa:'yes', servers:[]}), /Unexpected/);
  const m = await loginPage();
  globalThis.__login = {events:[], target:'tofa', methods:{serviceSignIn:false, plex:false, tofa:true, servers:[]}};
  let page = m.Login();
  assert.ok(find(page, e => e.props?.onClick?.name === 'handleTofa'));
  assert.equal(find(page, e => e.props?.id === 'password'), null);
  globalThis.__login.methods.tofa = false;
  page = m.Login();
  assert.equal(find(page, e => e.props?.value === 'tofa'), null);
  delete globalThis.__login;
});


test('Tofa approval completes the session before navigation', async t => {
  const m = await loginPage();
  const timer = globalThis.setTimeout;
  globalThis.setTimeout = f => { f(); return 0; };
  t.after(() => { globalThis.setTimeout = timer; delete globalThis.__login; });
  globalThis.__login = { events: [], tofa: [{status:'pending'}, {status:'signed_in', accessToken:'T'.repeat(43)}], target:'tofa', methods:{serviceSignIn:false, plex:false, tofa:true, servers:[]} };
  await find(m.Login(), e => e.props?.onClick?.name === 'handleTofa').props.onClick();
  assert.deepEqual(globalThis.__login.events.slice(0, 5), ['tofa-start:false', 'tofa-check', 'tofa-check', 'token', 'fresh']);
  assert.equal(globalThis.__login.events[5]?.replace, true);
});
