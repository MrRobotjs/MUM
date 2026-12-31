import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// A server account card shows when its owner last signed in to MUM and the
// owner's other server accounts. The owner's badge links to their MUM profile,
// named by username, else by display name.
async function load(touch = false) {
  return loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {UserCard} from './src/components/users/UserCard';
export const render=(user,onEdit,more)=>renderToString(React.createElement(UserCard,{user,onEdit,...more}));
`, {mock: {
    filter: s => /hooks\/useAccountDisplay$/.test(s) || s === '@tanstack/react-router' || /contexts(\/(AlertContext|AuthContext))?$/.test(s) || touch && /mediaQueryStore$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const useNavigate=()=>()=>{};export const Link=({to,params,children,...rest})=>React.createElement('a',{...rest,href:to.replace('$uuid',params.uuid)},children);"
      : /mediaQueryStore$/.test(s) ? "export const useMediaQuery=query=>query==='(hover: none)';"
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({user:{uuid:"me"},isOwner:true,isAdministrator:true,hasPermission:()=>true,hasAnyPermission:()=>true});'
      : /contexts/.test(s) ?'export const useAlerts=()=>({success(){},error(){}});'
      : "export const useAccountDisplay=()=>({current:null,formatTimestamp:(v,style)=>style==='date'?'DATE:'+v.slice(0,10):'FULL:'+v});",
  }});
}

const base = {uuid: '11111111-1111-4111-8111-111111111111', user_type: 'service', username: 'Jelly', display_name: 'Jelly', is_active: true,
  roles: [], linked_service_count: 0, service_type: 'jellyfin', server_nickname: 'Jelly++', server_id: 1, libraries: [], has_all_libraries: false, library_policy_known: true};

test('server account cards show MUM sign-in and linked accounts', async t => {
  // React keeps MessageChannels open after rendering; close them so the run ends.
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const [m, touch] = await Promise.all([load(), load(true)]);
  await t.test('unknown library access is not described as an empty share', () => {
    const html = m.render({...base, service_type: 'tofa', library_policy_known: false});
    assert.match(html, /Library access unavailable/);
    assert.doesNotMatch(html, /No libraries shared/);
    assert.match(m.render({...base, library_policy_known: true}), /No libraries shared/);
  });
  await t.test('only service cards expose editing between info and profile', () => {
    const html = m.render(base, () => {});
    assert.match(html, /title="Show Server Data"[\s\S]*title="Edit User"[\s\S]*title="View User Profile"/);
    assert.doesNotMatch(m.render({...base, user_type: 'local'}, () => {}), /title="Edit User"/);
    assert.doesNotMatch(m.render(base), /title="Edit User"/);
  });
  await t.test('library badges use the service color for partial and all-library access', () => {
    for (const service of ['plex', 'jellyfin']) {
      const color = `--badge-color:var(--color-${service}, var(--primary))`;
      const partial = m.render({...base, service_type: service, libraries: ['Movies', 'TV', 'Music', 'Anime', 'Books', 'Kids', 'More']}).replaceAll('<!-- -->', '');
      for (const label of ['Movies', '+1']) {
        const index = partial.indexOf(`>${label}</span>`);
        assert.notEqual(index, -1, `${service}: missing ${label}`);
        const before = partial.slice(0, index);
        assert.equal(before.lastIndexOf(color), before.lastIndexOf('--badge-color:'), `${service}: ${label}`);
      }
      const all = m.render({...base, service_type: service, has_all_libraries: true, libraries: ['Movies']}).replaceAll('<!-- -->', '');
      for (const label of ['All Libraries', '+1']) {
        const index = all.indexOf(`>${label}</span>`);
        assert.notEqual(index, -1, `${service}: missing ${label}`);
        const before = all.slice(0, index);
        assert.equal(before.lastIndexOf(color), before.lastIndexOf('--badge-color:'), `${service}: ${label}`);
      }
    }
  });
  await t.test('a library is removed from the whole badge on a touch screen, from its x with a mouse', () => {
    const user = {...base, libraries: ['Movies']};
    assert.match(m.render(user), /<button[^>]*disabled=""[^>]*aria-label="Remove Movies"/, 'the x waits for the mouse');
    const html = touch.render(user);
    assert.match(html, /<button[^>]*min-h-8[^>]*aria-label="Remove Movies"[^>]*>[\s\S]*?Movies<\/span>[\s\S]*?<\/button>/);
    assert.doesNotMatch(html, /<button[^>]*disabled=""[^>]*aria-label="Remove Movies"/);
  });
  await t.test('signed-in owner with another server account', () => {
    const html = m.render({...base, mum_last_login_at: '2026-11-15T10:00:00Z',
      linked_local_user: {uuid: '22222222-2222-4222-8222-222222222222', username: '', display_name: 'Jelly'},
      linked_accounts: [{uuid: '33333333-3333-4333-8333-333333333333', service_type: 'plex', server_nickname: 'Plex++', username: 'jelly_plex'}]});
    assert.match(html, /<a [^>]*title="Open Jelly&#x27;s MUM profile"[^>]*href="\/admin\/users\/22222222-2222-4222-8222-222222222222"[^>]*>[\s\S]*?Jelly<\/span>[\s\S]*?<\/a>/, 'a profile without a username still opens');
    assert.match(html, /Signed in:.*DATE:2026-11-15/);
    assert.match(html, />jelly_plex</);
    assert.match(html, /on Plex\+\+/);
    assert.doesNotMatch(html, /Linked to/);
  });
  await t.test('owner with a MUM username gets a badge that opens their profile', () => {
    const html = m.render({...base, linked_local_user: {uuid: '22222222-2222-4222-8222-222222222222', username: 'jelly-mum', display_name: 'jelly-mum'}, linked_accounts: []});
    assert.match(html, /<a [^>]*title="Open jelly-mum&#x27;s MUM profile"[^>]*href="\/admin\/users\/22222222-2222-4222-8222-222222222222"[^>]*>[\s\S]*?jelly-mum<\/span>[\s\S]*?<\/a>/);
    assert.doesNotMatch(html, /Linked to|MUM account|Signed in:/);
  });
  await t.test("a card in one person's servers panel leaves out who they are and their other accounts", () => {
    const html = m.render({...base, mum_last_login_at: '2026-11-15T10:00:00Z',
      linked_local_user: {uuid: '22222222-2222-4222-8222-222222222222', username: 'jelly-mum', display_name: 'jelly-mum'},
      linked_accounts: [{uuid: '33333333-3333-4333-8333-333333333333', service_type: 'plex', server_nickname: 'Plex++', username: 'jelly_plex'}]}, undefined, {showPerson: false, showMumSignIn: false});
    assert.match(html, />Jelly\+\+</);
    assert.doesNotMatch(html, /jelly-mum|jelly_plex|Signed in:/);
  });
  await t.test("a person's card has no MUM account badge", () => {
    assert.doesNotMatch(m.render({...base, user_type: 'local', servers: []}), /MUM account/);
    assert.match(m.render({...base, user_type: 'local', servers: [], no_server_access: true}), /No server access/);
  });
  await t.test('profile badge uses the MUM username, not display name', () => {
    const html = m.render({...base, mum_last_login_at: '2026-11-15T10:00:00Z', linked_local_user: {uuid: '22222222-2222-4222-8222-222222222222', username: 'admin', display_name: 'Administrator'}});
    assert.match(html, /title="Open admin&#x27;s MUM profile"[^>]*>[\s\S]*?admin<\/span>/);
    assert.doesNotMatch(html, /Administrator/);
  });
  await t.test('unowned account has neither', () => {
    const html = m.render({...base, linked_local_user: null, mum_last_login_at: null, linked_accounts: []});
    assert.doesNotMatch(html, /MUM account|Signed in:|Linked to/);
  });
});
