import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Settings → Media Servers: the switches and buttons follow the permissions
// for editing, removing, history imports and Auto Languages, one by one.
const load = () => loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';
import {MediaServiceServers} from './src/components/mediaServices/MediaServiceServers';import {MediaServiceList} from './src/components/mediaServices/MediaServiceList';
export const page=service=>renderToString(React.createElement(MediaServiceServers,{service}));
export const list=services=>renderToString(React.createElement(MediaServiceList,{services,loading:false}));
`, {mock: {
  filter: s => s === '@tanstack/react-router' || /contexts\/AuthContext$|\.\.\/contexts$|hooks\/(useServers|useAccountDisplay|useMediaServiceToggle)$|lib\/serverRoutes$|AutoLanguagesDialog$|HistoryImportDialog$/.test(s),
  module: s => s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{href:p.to},p.children);export const useNavigate=()=>()=>{};"
    : /AuthContext$/.test(s) ? 'const has=p=>globalThis.heldPermissions.includes(p);export const useAuth=()=>({isAdministrator:has("administrator"),hasPermission:has,hasAnyPermission:(...p)=>p.some(has)});'
    : /contexts$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
    : /useServers$/.test(s) ? "export const useServers=()=>({servers:[{id:1,server_nickname:'Home',service_type:'plex',url:'http://home.invalid',is_active:true,sign_in_waiting:globalThis.signInWaiting===true}],loading:false,error:null,refresh:async()=>{}});"
    : /useMediaServiceToggle$/.test(s) ? 'export const useMediaServiceToggle=()=>({busy:null,toggle(){}});'
    : /serverRoutes$/.test(s) ? "export const useServerRoutes=()=>({settingsSlug:()=>'home'});"
    : /Dialog$/.test(s) ? 'export const AutoLanguagesDialog=()=>null;export const HistoryImportDialog=()=>null;'
    : "export const useAccountDisplay=()=>({formatTimestamp:v=>v,formatRelative:v=>v});",
}});

test('media service buttons follow each permission', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.heldPermissions; });
  const m = await load();
  const service = {id: 'plex', name: 'Plex', description: '', enabled: true, serverCount: 1, features: []};
  const words = {'Add server': 'edit_media_servers', Edit: 'edit_media_servers', Remove: 'remove_media_servers', 'Import History': 'import_history', 'Auto Languages': 'auto_languages'};
  for (const held of ['view_media_servers', 'edit_media_servers', 'remove_media_servers', 'import_history', 'auto_languages']) {
    globalThis.heldPermissions = ['view_media_servers', held];
    const html = m.page(service);
    const buttons = [...html.matchAll(/<button[^>]*>(.*?)<\/button>/gs)].map(b => b[1].replace(/<[^>]+>/g, ''));
    for (const [label, permission] of Object.entries(words)) assert.equal(buttons.includes(label), permission === held, `${held}: ${label}`);
    assert.equal(html.includes('role="switch"'), held === 'edit_media_servers', held);
    assert.match(html, /Home/);
  }
  globalThis.heldPermissions = ['view_media_servers'];
  assert.match(m.list([service]), /View servers/);
  assert.doesNotMatch(m.list([service]), /Manage servers|Add server|role="switch"/);
  globalThis.heldPermissions = ['view_media_servers', 'edit_media_servers'];
  assert.match(m.list([service]), /Manage servers/);
});

test('a waiting server says so, and only administrators can allow it', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.heldPermissions; delete globalThis.signInWaiting; });
  const m = await load();
  const service = {id: 'plex', name: 'Plex', description: '', enabled: true, serverCount: 1, features: []};
  globalThis.heldPermissions = ['view_media_servers', 'edit_media_servers', 'administrator'];
  assert.doesNotMatch(m.page(service), /Nobody can sign in/);
  globalThis.signInWaiting = true;
  assert.match(m.page(service), /Nobody can sign in with this server yet[^]*Allow sign-in/);
  globalThis.heldPermissions = ['view_media_servers', 'edit_media_servers'];
  const html = m.page(service);
  assert.match(html, /An administrator has to allow it first/);
  assert.doesNotMatch(html, /Allow sign-in/);
});
