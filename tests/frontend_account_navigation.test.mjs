import test from 'node:test';
import assert from 'node:assert/strict';
import {loadFrontend} from './frontendLoader.mjs';

test('account sidebar links to each section and highlights the current one', async () => {
  const m = await loadFrontend("export {NavAccount} from './src/components/layout/NavAccount';", {mock: {
    filter: /^react\/jsx-runtime$|^@tanstack\/react-router$|^@fortawesome\/|components\/ui\/sidebar$|hooks\/usePlans$|hooks\/useProfile$/,
    module: path => ( path === 'react/jsx-runtime' ? 'export const jsx=(type,props,key)=>({type,props,key});export const jsxs=jsx;' :
      path === '@tanstack/react-router' ? 'export const Link="Link";export const useLocation=()=>({search:globalThis.accountSearch});' :
      path.endsWith('usePlans') ? 'export const useSubscriptionsFeature=()=>globalThis.accountPlans===true;' :
      path.endsWith('useProfile') ? 'export const useProfilesFeature=()=>globalThis.accountProfiles===true;' :
      path.startsWith('@fortawesome/react') ? 'export const FontAwesomeIcon="Icon";' :
      path.startsWith('@fortawesome/') ? 'export const faBell="bell",faCreditCard="card",faKey="key",faLink="link",faSliders="sliders",faUser="user",faUserLock="lock";' :
      ['SidebarGroup','SidebarGroupContent','SidebarGroupLabel','SidebarMenu','SidebarMenuButton','SidebarMenuItem'].map(n=>`export const ${n}=${JSON.stringify(n)};`).join('') + 'export const useSidebar=()=>({isMobile:true,setOpenMobile:v=>globalThis.accountMobile=v});')
  }});
  const walk = n => n && typeof n === 'object' ? [n, ...[n.props?.children].flat().flatMap(walk)] : [];
  globalThis.accountSearch = {tab:'notifications'};
  const nodes = walk(m.NavAccount());
  const links = nodes.filter(n => n.type === 'Link');
  assert.deepEqual(links.map(n => n.props.search.tab), ['overview','credentials','linked-accounts','preferences','notifications']);
  assert.deepEqual(nodes.filter(n => n.type === 'SidebarMenuButton').map(n => n.props.isActive), [false,false,false,false,true]);
  globalThis.accountPlans = true;
  assert.deepEqual(walk(m.NavAccount()).filter(n => n.type === 'Link').map(n => n.props.search.tab), ['overview','credentials','linked-accounts','subscription','preferences','notifications']);
  globalThis.accountPlans = false;
  globalThis.accountProfiles = true;
  assert.deepEqual(walk(m.NavAccount()).filter(n => n.type === 'Link').map(n => n.props.search.tab), ['overview','privacy','credentials','linked-accounts','preferences','notifications']);
  globalThis.accountProfiles = false;
  links[0].props.onClick();
  assert.equal(globalThis.accountMobile, false);
  globalThis.accountSearch = {};
  assert.equal(walk(m.NavAccount()).filter(n => n.type === 'SidebarMenuButton')[0].props.isActive, true);
});
