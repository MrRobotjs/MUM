import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const UUID = '0123abcd-0123-4abc-8abc-0123456789ab';
const request = (extra = {}) => ({id: 3, media_type: 'movie', tmdb_id: 603, album_id: null, artist: null, title: 'The Matrix', year: 1999, poster_url: null, seasons: [], is_4k: false, status: 'pending', decline_reason: null,
  mine: false, following: false, followers: 0, revision: 2, created_at: '2026-12-06T10:00:00Z', updated_at: '2026-12-08T10:00:00Z',
  download: null, download_stage: null, requested_by: {uuid: UUID, name: 'Maya'}, decided_by: null, decided_at: null, failure: null, requested_again: null, searching: null, arr: null, options: null, ...extra});

test('the Requests address keeps the tab and its filters', async () => {
  const a = await loadFrontend("export * from './src/lib/requestsPage'");
  assert.deepEqual(a.requestsSearch({}), {});
  assert.deepEqual(a.requestsSearch({tab: 'all', status: 'failed', type: 'album', sort: 'oldest', q: ' maya '}), {tab: 'all', status: 'failed', type: 'album', sort: 'oldest', q: 'maya'});
  // Unknown values, the defaults and a status outside All requests are left out.
  assert.deepEqual(a.requestsSearch({tab: 'x', status: 'failed', type: 'book', sort: 'newest', q: '  ', other: 1}), {});
  assert.deepEqual(a.requestsSearch({tab: 'mine', status: 'failed'}), {tab: 'mine'});
  assert.deepEqual(a.requestsSearch({tab: 'all', status: 'all'}), {tab: 'all'});
  // A title like 1917 arrives as a number; more than the server takes is no search.
  assert.deepEqual(a.requestsSearch({q: 1917}), {q: '1917'});
  assert.deepEqual(a.requestsSearch({q: 'x'.repeat(101)}), {});
});

test('the tabs follow the permissions, and Failed shows only when something failed', async () => {
  const a = await loadFrontend("export * from './src/lib/requestsPage'");
  const reviewer = {view: true, review: true, administrator: false};
  assert.deepEqual(a.requestsTabs(reviewer, 0), ['pending', 'all', 'mine']);
  assert.deepEqual(a.requestsTabs(reviewer, 2), ['pending', 'failed', 'all', 'mine']);
  assert.deepEqual(a.requestsTabs({...reviewer, administrator: true}, 0), ['pending', 'all', 'mine', 'blocklist']);
  assert.deepEqual(a.requestsTabs({view: false, review: false, administrator: false}, 2), ['mine']);
  // A link to Failed keeps working once nothing has failed.
  assert.deepEqual(a.requestsTabs(reviewer, 0, 'failed'), ['pending', 'failed', 'all', 'mine']);
  assert.equal(a.openRequestsTab(undefined, ['pending', 'all', 'mine'], reviewer), 'pending');
  assert.equal(a.openRequestsTab('blocklist', ['pending', 'all', 'mine'], reviewer), 'pending');
  assert.equal(a.openRequestsTab('all', ['pending', 'all', 'mine'], reviewer), 'all');
  assert.equal(a.openRequestsTab(undefined, ['pending', 'all', 'mine'], {...reviewer, review: false}), 'mine');
});

test('the lists ask the server for the search, type and order', async t => {
  const a = await loadFrontend("export {reviewPath,fetchRequestCounts} from './src/lib/requestReview';export {myRequestsPath} from './src/lib/requests';export {filterBlocklist} from './src/lib/requestBlocklist'");
  const filters = {q: 'maya & co', type: 'tv', sort: 'oldest'};
  assert.equal(a.reviewPath('pending', filters), '/api/admin-requests?status=pending&search=maya+%26+co&media_type=tv&sort=oldest');
  // The server has its own words for two of the stages.
  assert.equal(a.reviewPath('searching'), '/api/admin-requests?status=searching');
  assert.equal(a.reviewPath('almost_ready'), '/api/admin-requests?status=downloaded');
  assert.equal(a.reviewPath('downloading'), '/api/admin-requests?status=downloading');
  assert.equal(a.reviewPath('available'), '/api/admin-requests?status=completed');
  assert.equal(a.reviewPath('all', {}, 40), '/api/admin-requests?status=all&before=40');
  assert.equal(a.myRequestsPath(filters, 7), '/api/requests?scope=mine&search=maya+%26+co&media_type=tv&sort=oldest&before=7');

  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  let data = {pending: 3, failed: 1, other: 2};
  globalThis.fetch = async () => Response.json({data});
  assert.deepEqual(await a.fetchRequestCounts('/api/admin-requests/summary'), {pending: 3, failed: 1});
  for (data of [{pending: 3}, {pending: -1, failed: 0}, null]) await assert.rejects(a.fetchRequestCounts('/api/admin-requests/summary'));

  // The blocklist arrives whole, newest first, so the browser narrows it.
  const blocked = (title, extra) => ({title, media_type: 'movie', artist: null, blocked_by: 'Admin', ...extra});
  const titles = [blocked('Élan'), blocked('Blonde', {media_type: 'album', artist: 'Frank Ocean'}), blocked('Heat', {blocked_by: null})];
  const names = f => a.filterBlocklist(titles, f).map(x => x.title);
  assert.deepEqual(names({}), ['Élan', 'Blonde', 'Heat']);
  assert.deepEqual(names({sort: 'oldest'}), ['Heat', 'Blonde', 'Élan']);
  assert.deepEqual(names({q: 'élan'}), ['Élan']);
  assert.deepEqual(names({q: 'OCEAN'}), ['Blonde']);
  assert.deepEqual(names({q: 'admin', type: 'movie'}), ['Élan']);
});

// Draws a request with the given components, without a server or a router.
async function drawing(t) {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const {draw} = await loadFrontend(`import React from 'react';import {renderToString} from 'react-dom/server';
import {RequestCard} from './src/components/discover/RequestCard';import {ReviewRow,MyRequestRow} from './src/components/discover/RequestRow';import {SelectionBar} from './src/components/discover/RequestSelection';
const parts={SelectionBar,RequestCard,ReviewRow,MyRequestRow};
export const draw=(name,props)=>renderToString(React.createElement(parts[name],props)).replaceAll('<!-- -->','');`, {mock: {
    filter: s => /@tanstack\/react-router$|useAccountDisplay$|DeleteRequestDialog$/.test(s),
    module: s => s.includes('react-router') ? "import React from 'react';export const Link=({children,className})=>React.createElement('a',{className},children)"
      : s.includes('useAccountDisplay') ? "export const useAccountDisplay=()=>({formatRelative:v=>'on '+v.slice(5,10)})"
      : 'export const DeleteRequestDialog=()=>null',
  }});
  return draw;
}

const decisions = {busy: () => false, approve() {}, retry() {}, decline() {}, approveWithOptions() {}, dialogs: null};
const text = html => html.replace(/<svg.*?<\/svg>/gs, '').replace(/<[^>]+>/g, '|').replace(/\|+/g, '|');

test('a pending request is a card with its decisions, for people who may decide', async t => {
  const draw = await drawing(t);
  const show = request({media_type: 'tv', title: 'Lanterns', seasons: [0, 1, 2], is_4k: true, followers: 2});
  const html = draw('RequestCard', {request: show, decisions, onDeleted: async () => {}});
  for (const words of ['Show', '4K', 'Lanterns', '(1999)', 'Seasons 1, 2 and Specials', 'Maya', 'on 12-06', '2 more people want it', 'Approve', 'Decline'])
    assert.ok(text(html).includes(words), words);
  assert.match(html, /aria-label="More for Lanterns"/);
  assert.doesNotMatch(text(html), /Pending/, 'the tab already says so');
  assert.ok(text(draw('RequestCard', {request: request({media_type: 'album', tmdb_id: null, album_id: UUID, artist: 'Low Tide Choir'}), decisions})).includes('Low Tide Choir'));
  const viewer = draw('RequestCard', {request: show, decisions: null});
  assert.doesNotMatch(viewer, /Approve|Decline|More for|<button/);
  // Someone who may only delete gets the menu alone.
  const deleter = draw('RequestCard', {request: show, decisions: null, onDeleted: async () => {}});
  assert.match(deleter, /More for Lanterns/);
  assert.doesNotMatch(text(deleter), /Approve|Decline/);
});

test('pending requests can be picked to decide on together', async t => {
  const draw = await drawing(t);
  const card = checked => draw('RequestCard', {request: request(), decisions, selection: {checked, toggle() {}}});
  assert.match(card(false), /aria-checked="false"[^>]*aria-label="Select The Matrix"|aria-label="Select The Matrix"[^>]*aria-checked="false"/);
  assert.match(card(true), /<li class="[^"]*ring-primary/);
  assert.doesNotMatch(draw('RequestCard', {request: request(), decisions}), /role="checkbox"/);
  const bar = picked => draw('SelectionBar', {picked, total: 7, onAll() {}, onApprove() {}, onDecline() {}});
  assert.match(text(bar(0)), /Select all/);
  assert.doesNotMatch(text(bar(0)), /Approve|Clear/);
  for (const words of ['3 of 7 selected', 'Clear', 'Decline 3', 'Approve 3']) assert.ok(text(bar(3)).includes(words), words);
  assert.match(bar(3), /aria-checked="mixed"/);
  assert.match(bar(7), /aria-checked="true"/);
});

test('a row says what happened to a request', async t => {
  const draw = await drawing(t);
  const row = (extra, props = {}) => draw('ReviewRow', {request: request(extra), decisions, onDeleted: async () => {}, ...props});
  const pending = row({followers: 1});
  assert.match(text(pending), /Pending/);
  assert.match(text(pending), /1 more person wants it/);
  assert.match(pending, /More for The Matrix/);

  const failed = row({status: 'failed', failure: 'Radarr can’t be reached', decided_by: {uuid: UUID, name: 'Admin'}, decided_at: '2026-12-07T10:00:00Z'});
  for (const words of ['Failed', 'Radarr can’t be reached', 'Retry', 'Approved on 12-07 by Admin']) assert.ok(text(failed).includes(words), words);
  const seen = row({status: 'failed', failure: 'Radarr can’t be reached'}, {decisions: null, onDeleted: undefined});
  assert.doesNotMatch(seen, /Retry|More for|<button/);

  // Another open request for the same can't be overtaken, so the row says so instead of offering Retry.
  const again = row({status: 'failed', failure: 'Radarr can’t be reached', requested_again: 'pending'});
  assert.ok(text(again).includes('Requested again, |waiting in Pending|'), text(again));
  assert.doesNotMatch(again, /Retry/);
  assert.match(again, /More for The Matrix/);
  const decided = text(row({status: 'failed', failure: 'Radarr can’t be reached', requested_again: 'processing'}));
  assert.ok(decided.includes('Requested again and already approved'));
  assert.doesNotMatch(decided, /Retry|waiting in Pending/);

  const searching = {sent_at: '2026-12-07T10:00:00Z', searches: 2, last_searched_at: '2026-12-09T10:00:00Z', keep_searching: false, still_searching: true};
  const sent = text(row({status: 'processing', searching, arr: {kind: 'radarr', ready: false}}));
  for (const words of ['Searching', 'Waiting for download in Radarr', 'Sent on 12-07 · searched 2 times, last on 12-09', 'Still searching after 14 days; Keep searching is off for this app']) assert.ok(sent.includes(words), words);
  assert.ok(text(row({status: 'processing', download_stage: 'downloaded', searching, arr: {kind: 'radarr', ready: true}})).includes('Almost ready|In Radarr, not in a library yet'));

  const downloading = row({status: 'processing', searching, arr: {kind: 'radarr', ready: false}, download: {percent: 62, state: 'downloading', eta: null, downloads: 1}});
  assert.match(text(downloading), /Downloading 62%/);
  assert.match(downloading, /role="progressbar"/);
  assert.doesNotMatch(text(downloading), /Waiting for download/);

  const declined = text(row({status: 'declined', decline_reason: 'Not here', decided_by: {uuid: UUID, name: 'Admin'}, decided_at: '2026-12-07T10:00:00Z'}));
  for (const words of ['“Not here”', 'Declined on 12-07 by Admin']) assert.ok(declined.includes(words), words);
  assert.ok(text(row({status: 'completed'})).includes('Added on 12-08'));
  assert.ok(text(row({is_4k: true})).includes('Movie · 4K'));
});

test('your own rows offer Cancel request while pending, and Leave when you follow', async t => {
  const draw = await drawing(t);
  const row = extra => text(draw('MyRequestRow', {request: request({mine: true, ...extra}), busy: false, onWithdraw() {}}));
  assert.match(row({}), /Movie · Requested on 12-06.*Cancel request/);
  assert.match(row({mine: false, following: true, status: 'approved'}), /Following since on 12-06.*Leave/);
  assert.doesNotMatch(row({status: 'completed'}), /Cancel request|Leave/);
});
