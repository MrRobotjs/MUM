import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('header account menu offers account actions, and settings to whoever can change any', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.accountMenuHeld; delete globalThis.accountMenuProfiles; });
  const m = await loadFrontend(`
import React from 'react'; import {renderToString} from 'react-dom/server';
import {NavUser} from './src/components/layout/NavUser';
export const render=()=>renderToString(React.createElement(NavUser,{user:{name:'Alex',username:'alex123',email:'alex@example.test',avatar:''}}));`, {mock:{
    filter:s => s === '@tanstack/react-router' || /contexts\/AuthContext$|contexts\/ThemeContext$|components\/ui\/dropdown-menu$|components\/ui\/sidebar$|hooks\/useProfile$/.test(s),
    module:s => s === '@tanstack/react-router' ? 'export const useNavigate=()=>()=>{};' : /AuthContext$/.test(s) ? 'export const useAuth=()=>({hasPermission:p=>globalThis.accountMenuHeld.includes(p)});' : /useProfile$/.test(s) ? 'export const useProfilesFeature=()=>globalThis.accountMenuProfiles!==false;' : /ThemeContext$/.test(s) ? "export const useTheme=()=>({theme:'dark',setTheme(){}});" : /sidebar$/.test(s) ? `import React from 'react'; export const useSidebar=()=>({isMobile:false}); export const SidebarMenu=({children})=>React.createElement('div',null,children), SidebarMenuItem=SidebarMenu, SidebarMenuButton=({children,...p})=>React.createElement('button',p,children);` : `import React from 'react';
export const DropdownMenu=({children})=>React.createElement('div',null,children);
export const DropdownMenuTrigger=({children})=>children;
export const DropdownMenuContent=({children})=>React.createElement('div',null,children);
export const DropdownMenuGroup=DropdownMenu,DropdownMenuLabel=DropdownMenu,DropdownMenuItem=DropdownMenu,DropdownMenuSeparator=()=>null;`,
  }});
  globalThis.accountMenuHeld = ['general_settings'];
  const admin = m.render();
  assert.match(admin, /aria-label="Account menu"/);
  assert.doesNotMatch(admin, /alex123/);
  assert.match(admin, /Appearance/);
  assert.match(admin, /Dark/);
  assert.match(admin, /Account Settings/);
  assert.match(admin, /App Settings/);
  assert.match(admin, /Log out/);
  assert.ok(admin.indexOf('View Profile') > 0 && admin.indexOf('View Profile') < admin.indexOf('Account Settings'));
  globalThis.accountMenuProfiles = false;
  assert.doesNotMatch(m.render(), /View Profile/);
  globalThis.accountMenuHeld = ['view_users'];
  assert.doesNotMatch(m.render(), /App Settings/);
});

test('choosing a page in the account menu closes it; Appearance stays open to cycle themes', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.accountMenuHeld; delete globalThis.accountMenuItems; delete globalThis.accountMenuNavigations; });
  const m = await loadFrontend(`
import React from 'react'; import {renderToString} from 'react-dom/server';
import {NavUser} from './src/components/layout/NavUser';
export const render=()=>renderToString(React.createElement(NavUser,{user:{name:'Alex',avatar:''}}));`, {mock:{
    filter:s => s === '@tanstack/react-router' || /contexts\/AuthContext$|contexts\/ThemeContext$|components\/ui\/dropdown-menu$|hooks\/useProfile$/.test(s),
    module:s => s === '@tanstack/react-router' ? 'export const useNavigate=()=>to=>(globalThis.accountMenuNavigations??=[]).push(to.to);' : /AuthContext$/.test(s) ? 'export const useAuth=()=>({hasPermission:p=>globalThis.accountMenuHeld.includes(p)});' : /useProfile$/.test(s) ? 'export const useProfilesFeature=()=>globalThis.accountMenuProfiles!==false;' : /ThemeContext$/.test(s) ? "export const useTheme=()=>({theme:'dark',setTheme(){}});" : `import React from 'react';
export const DropdownMenu=({children})=>React.createElement('div',null,children);
export const DropdownMenuTrigger=({children})=>children;
export const DropdownMenuContent=DropdownMenu,DropdownMenuGroup=DropdownMenu,DropdownMenuLabel=DropdownMenu,DropdownMenuSeparator=()=>null;
export const DropdownMenuItem=({children,onSelect})=>{(globalThis.accountMenuItems??=[]).push(onSelect);return React.createElement('div',null,children);};`,
  }});
  globalThis.accountMenuItems = [];
  globalThis.accountMenuHeld = ['general_settings'];
  m.render();
  const [profile, account, settings, appearance] = globalThis.accountMenuItems;
  const kept = select => { let prevented = false; select({ preventDefault() { prevented = true; } }); return prevented; };
  assert.equal(kept(profile), false, 'View Profile must close the menu');
  assert.equal(kept(account), false, 'Account Settings must close the menu');
  assert.equal(kept(settings), false, 'App Settings must close the menu');
  assert.equal(kept(appearance), true, 'Appearance must stay open');
  assert.equal(globalThis.accountMenuNavigations.length, 3);
  assert.equal(globalThis.accountMenuNavigations[0], '/profile');
  assert.equal(globalThis.accountMenuNavigations[2], '/admin/settings/general');
  // Without General Settings it opens the overview of the settings they have.
  globalThis.accountMenuItems = [];
  globalThis.accountMenuHeld = ['discover_settings'];
  m.render();
  globalThis.accountMenuItems[2]({ preventDefault() {} });
  assert.equal(globalThis.accountMenuNavigations.at(-1), '/admin/settings');
});
