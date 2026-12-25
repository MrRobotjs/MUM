import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const person = name => ({uuid: '3f8f0f6e-6c1c-4a55-9d0b-0d6f8f0f2a11', name});
const request = (over = {}) => ({id: 1, media_type: 'movie', tmdb_id: 603, album_id: null, artist: null, title: 'The Matrix', year: 1999, poster_url: null, seasons: [], is_4k: false, status: 'pending', decline_reason: null,
  mine: false, following: false, followers: 0, revision: 1, created_at: 'Dec 10', updated_at: 'Dec 10', download: null, download_stage: null, requested_by: person('Emma'), decided_by: null, decided_at: null,
  failure: null, requested_again: null, searching: null, arr: null, options: null, ...over});

test('Manage panel', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.manage; });
  const {draw} = await loadFrontend(`import React from 'react';import {renderToString} from 'react-dom/server';import {ManageTitlePanel} from './src/components/discover/ManageTitlePanel';
import {ApiError} from './src/util/apiClient';globalThis.NotFound=()=>new ApiError('Not found',404);
export const draw=props=>renderToString(React.createElement(ManageTitlePanel,{issues:[],decisions:{busy:()=>false},open:true,onOpenChange(){},...props}));`, {mock: {
    filter: s => /@tanstack\/react-router$|useAccountDisplay$|contexts\/AuthContext$|useRequestReview$|\/BlockTitleDialog$|\/DeleteRequestDialog$|\/RequestDecisions$|ui\/side-drawer$|issues\/IssueCard$|useIssues$|users\/AccountSettings$/.test(s),
    module: s => /react-router$/.test(s) ? `import React from 'react';export const Link=({children,search,to,className})=>React.createElement('a',{'data-search':JSON.stringify(search),className},children);`
      : /useAccountDisplay$/.test(s) ? 'export const useAccountDisplay=()=>({formatRelative:x=>x});'
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:globalThis.manage.may==="all",hasPermission:p=>globalThis.manage.may==="all"||globalThis.manage.may.includes(p)});'
      : /useRequestReview$/.test(s) ? 'export const useRequestArrPage=()=>globalThis.manage.arr??{};export const useTitleRequests=()=>[];'
      : /BlockTitleDialog$/.test(s) ? 'export const BlockTitleDialog=()=>null;export const useUnblockTitle=()=>({});'
      : /DeleteRequestDialog$/.test(s) ? 'export const DeleteRequestDialog=()=>null;'
      : /RequestDecisions$/.test(s) ? 'export const useRequestDecisions=()=>({});'
      : /side-drawer$/.test(s) ? `import React from 'react';export const SideDrawer=({title,children})=>React.createElement('div',{},title,children);`
      : /IssueCard$/.test(s) ? 'export const IssueAbout=()=>null;export const IssueStatusPill=()=>null;'
      : /useIssues$/.test(s) ? 'export const useIssueList=()=>({});' : 'export const SettingIcon=()=>null,TabHeading=()=>null;',
  }});
  const title = {media_type: 'movie', tmdb_id: 603, title: 'The Matrix', blocked: false};
  const panel = (requests, {may = 'all', arr, ...props} = {}) => { globalThis.manage = {may, arr}; return draw({title, requests, ...props}).replaceAll('<!-- -->', ''); };

  await t.test('a pending request has every decision in words', () => {
    const html = panel([request({followers: 2})]);
    for (const want of [/Manage movie/, />Emma</, /Requested Dec 10/, />Pending</, /Approve<\/button>/, /Decline<\/button>/, /Approve with options<\/button>/, /Delete request<\/button>/, /Also want it<\/dt><dd[^>]*>2 people/]) assert.match(html, want);
    assert.doesNotMatch(html, /Open in Radarr/, 'it was not sent');
  });
  await t.test('people see only what they may do', () => {
    const reviewer = panel([request()], {may: ['review_requests']});
    assert.match(reviewer, /Approve<\/button>/);
    assert.doesNotMatch(reviewer, /Delete request|Block this/);
    const deleter = panel([request()], {may: ['delete_requests']});
    assert.match(deleter, /Delete request<\/button>/);
    assert.doesNotMatch(deleter, /Approve|Decline/);
    assert.doesNotMatch(panel([request({status: 'processing'})], {may: ['review_requests'], arr: {page: {kind: 'radarr', app_name: 'Main', url: 'https://x.test/movie/603'}}}), /Open in Radarr/);
  });
  await t.test('a failed request is retried or declined, unless it was requested again', () => {
    const failed = request({status: 'failed', failure: 'Radarr is unreachable or timed out', decided_by: person('Admin'), decided_at: 'Dec 11'});
    const html = panel([failed]);
    for (const want of [/Radarr is unreachable/, /Retry<\/button>/, /Decline<\/button>/, /Approved by<\/dt><dd[^>]*>Admin · Dec 11/]) assert.match(html, want);
    assert.doesNotMatch(panel([{...failed, requested_again: 'approved'}]), /Retry<\/button>/);
  });
  await t.test('seasons that can be watched are green, 4K by its own copies', () => {
    const show = {title: {...title, media_type: 'tv'}, seasons: [{season_number: 1, available: true, available_4k: false}]};
    const chips = html => [...html.matchAll(/title="(Available|Not available yet)"[^>]*><span[^>]*>(\w+)/g)].map(m => `${m[2]}:${m[1]}`);
    assert.deepEqual(chips(panel([request({media_type: 'tv', seasons: [0, 1, 2]})], show)), ['Specials:Not available yet', '1:Available', '2:Not available yet']);
    assert.deepEqual(chips(panel([request({media_type: 'tv', seasons: [1], is_4k: true})], show)), ['1:Not available yet']);
    assert.match(panel([request({media_type: 'tv'})], show), /Manage show[\s\S]*Block this show/);
  });
  await t.test('progress and searches are on the request itself', () => {
    const html = panel([request({status: 'processing', download: {state: 'downloading', percent: 64, eta: null, downloads: 1}, searching: {sent_at: 'x', searches: 6, last_searched_at: '2 hours ago', keep_searching: true, still_searching: false}})]);
    assert.match(html, /Downloading 64%/);
    assert.match(html, /Last searched<\/dt><dd[^>]*>2 hours ago · 6 times/);
    assert.doesNotMatch(html, />Downloads</);
  });
  await t.test('a sent title opens in its Arr app', () => {
    const sent = [request({status: 'processing'})];
    assert.match(panel(sent), /Open in Radarr<[\s\S]*Looking it up/);
    assert.match(panel(sent, {arr: {page: {kind: 'radarr', app_name: 'Main', url: 'https://x.test/movie/603'}}}), /<a href="https:\/\/x\.test\/movie\/603" target="_blank" rel="noopener noreferrer"/);
    assert.match(panel(sent, {arr: {page: {kind: 'radarr', app_name: 'Main', url: null}}}), /Main doesn’t have it any more/);
    assert.match(panel(sent, {arr: {error: Error('Radarr is unreachable or timed out')}}), /Radarr is unreachable/);
    assert.doesNotMatch(panel(sent, {arr: {error: globalThis.NotFound()}}), /Open in Radarr/);
    assert.match(panel([request({status: 'processing', is_4k: true})]), /Open in Radarr \(4K\)/);
  });
  await t.test('a blocked title can be unblocked, and the Requests page opens on this title', () => {
    assert.match(panel([request()], {title: {...title, blocked: true}}), /Unblock this movie/);
    assert.match(panel([request()]), /data-search="\{&quot;tab&quot;:&quot;all&quot;,&quot;q&quot;:&quot;The Matrix&quot;\}"/);
    assert.doesNotMatch(panel([]), /Show on the Requests page/);
  });
});
