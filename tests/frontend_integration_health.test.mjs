import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

test('server health shows integrations independently of media servers', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const m = await loadFrontend(`
    import React from 'react';
    import { renderToString } from 'react-dom/server';
    import { ServerStatusCard } from './src/components/dashboard/ServerStatusCard';
    export const render = () => renderToString(React.createElement(ServerStatusCard));
  `, { mock: {
    filter: s => s === 'swr' || s === '@tanstack/react-router' || /lib\/dashboard$|lib\/realtimeSocket$|hooks\/(useServers|useAccountDisplay|useArrApps)$|contexts$|contexts\/AuthContext$|arrApps\/ArrMark$/.test(s),
    module: s => s === 'swr' ? 'export default () => ({data:new Map(),mutate:()=>{}});'
      : s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{href:p.to},p.children);"
      : /lib\/dashboard$/.test(s) ? `export const fetchServerHealth=()=>{};export const fetchIntegrationHealth=()=>{};export const useDashboardData=key=>key==='dashboard:integration-health'?{data:globalThis.healthIntegrations,loading:false,error:null,mutate:()=>{}}:{data:{data:{summary:{total_servers:0,online:0,offline:0,disabled:0,unchecked:0},servers:[]},meta:{generated_at:''}},loading:false,error:null,mutate:()=>{}};`
      : /realtimeSocket$/.test(s) ? 'export const subscribeToChannel=()=>()=>{};'
      : /useServers$/.test(s) ? 'export const useServers=()=>({servers:[]});'
      : /useArrApps$/.test(s) ? 'export const useArrApps=()=>({apps:[]});'
      : /useAccountDisplay$/.test(s) ? "export const useAccountDisplay=()=>({formatTimestamp:v=>'CHECKED '+v});"
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({hasPermission:()=>true});'
      : /contexts$/.test(s) ? 'export const useAlerts=()=>({success:()=>{},error:()=>{}});'
      : "import React from 'react';export const ArrIcon=({kind})=>React.createElement('img',{src:'/images/arr/'+kind+'.png',alt:''});",
  }});
  t.after(() => { delete globalThis.healthIntegrations; });
  const hour = new Date().toISOString().slice(0, 13) + ':00:00Z';
  globalThis.healthIntegrations = [{id:1,kind:'radarr',name:'Movies',status:'online',checked_at:hour,hours:[{hour,checks:2,up:2}]},{id:2,kind:'sonarr',name:'Shows',status:'unchecked',checked_at:null,hours:[]}];
  const html = m.render();
  assert.match(html, /Integrations/);
  assert.match(html, /Movies/);
  assert.match(html, /Online/);
  assert.match(html, /Shows/);
  assert.match(html, /Unknown/);
  assert.match(html, /Last 24 hours: 100% uptime/);
  assert.match(html, /Last 24 hours: no data/);
  assert.doesNotMatch(html, /CHECKED |Not checked/);
  assert.match(html, /images\/arr\/radarr\.png/);
  assert.match(html, /images\/arr\/sonarr\.png/);
});
