import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

test('issue list and detail use server badges and omit missing artwork', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const app = await loadFrontend(`import React from 'react';import {renderToStaticMarkup} from 'react-dom/server';import {IssueAbout,IssueCard} from './src/components/issues/IssueCard';import {IssueRow} from './src/components/issues/IssueRow';export const about=issue=>renderToStaticMarkup(React.createElement(IssueAbout,{issue}));export const card=issue=>renderToStaticMarkup(React.createElement(IssueCard,{issue}));export const row=issue=>renderToStaticMarkup(React.createElement(IssueRow,{issue}));`, {mock:{
    filter:s=>s==='@tanstack/react-router'||/library\/LibraryOverview$|contexts\/AlertContext$|hooks\/(useIssues|useAccountDisplay|useResolvedIconDefinition)$/.test(s),
    module:s=>s==='@tanstack/react-router'?`import React from 'react';export const Link=p=>React.createElement('a',{href:'#'},p.children);`
      :/LibraryOverview$/.test(s)?`import React from 'react';export const Poster=()=>React.createElement('span',{'data-poster':true},'poster');`
      :/AlertContext$/.test(s)?'export const useAlerts=()=>({success(){},error(){}});'
      :/useIssues$/.test(s)?'export const useRefreshIssues=()=>()=>{};'
      :/useAccountDisplay$/.test(s)?"export const useAccountDisplay=()=>({timeZone:'America/Denver'});"
      :'export const useResolvedIconDefinition=()=>null;',
  }});
  const issue={id:4,subject:'Offline',kind:'connection',server:'Plex++',server_id:1,service_type:'plex',server_color:'#123456',media_type:null,season:null,episode:null,title:null,poster_url:null,year:null,status:'open',visibility:'public',posts:1,followers:0,mine:true,created_at:'2026',last_post_at:'2026'};
  for (const html of [app.about(issue), app.card(issue)]) {
    assert.match(html, /--color-plex:#123456/);
    assert.match(html, /Plex\+\+/);
    assert.match(html, /Can’t connect/);
  }
  assert.doesNotMatch(app.card(issue), /data-poster|data-icon="server"/);
  assert.doesNotMatch(app.card({...issue,media_type:'movie',title:'Film',poster_url:null}), /data-poster/);
  assert.match(app.card({...issue,media_type:'movie',title:'Film',poster_url:'/poster'}), /data-poster/);
  const row = {...issue,progress:'backlog'};
  const withReply = {...row,created_at:'2026-12-14T05:46:00Z',last_post_at:'2026-07-08T15:10:00Z',posts:2};
  assert.match(app.row(withReply), /<time [^>]*title="Dec 13, 2026, 10:46 PM MST"/);
  assert.match(app.card(withReply), /<time [^>]*title="Dec 13, 2026, 10:46 PM MST"/);
  assert.match(app.card(withReply), /<time [^>]*title="Jul 8, 2026, 9:10 AM MDT"/);
  assert.doesNotMatch(app.row(row), /data-poster/);
  assert.doesNotMatch(app.row({...row,media_type:'movie',title:'Film'}), /data-poster/);
  assert.match(app.row({...row,media_type:'movie',title:'Film',poster_url:'/poster'}), /data-icon="circle-dot"[\s\S]*data-poster[\s\S]*>Offline</);
  assert.doesNotMatch(app.about({...issue,server:null,server_id:null,service_type:null,server_color:null}), /--color-plex|Plex\+\+/);
});
