import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// A server's Libraries table sorts in the browser (a server has few
// libraries): it shows the server's libraries A–Z by default, with the
// columns the chosen records can fill.
async function load() {
  return loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {ServerLibrariesCard} from './src/components/servers/ServerLibrariesCard';
export const render=(serviceType='plex')=>renderToString(React.createElement(ServerLibrariesCard,{serverId:2,serverSlug:'plex/plex++',serviceType,syncDisabled:false}));
export {setAccessToken} from './src/store/authStore';
`, {mock: {
    filter: s => s === 'swr' || s === '@tanstack/react-router' || /contexts\/AuthContext$|contexts\/AlertContext$|hooks\/useAccountDisplay$|hooks\/useScheduledTasks$/.test(s),
    module: s => s === 'swr' ? 'export default (key)=>{globalThis.librariesTable.key=key;return {data:globalThis.librariesTable.data,isLoading:false,mutate:async()=>{}};};'
      : s === '@tanstack/react-router' ? 'export const Link=p=>p.children;'
      : /AuthContext$/.test(s) ? "export const useAuth=()=>({user:{uuid:'admin'},isAdministrator:true,hasPermission:()=>true,hasAnyPermission:()=>true});"
      : /AlertContext$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
      : /useScheduledTasks$/.test(s) ? 'export const useScheduledTasks=()=>({tasks:globalThis.librariesTable.tasks??[],refresh:async()=>{}});'
      : "export const useAccountDisplay=()=>({formatTimestamp:v=>'AT:'+v,formatRelative:v=>'AGO:'+v});",
  }});
}

const library = (id, name, extra = {}) => ({id, external_id: String(id), name, library_type: 'movie', item_count: 10, parent_count: null, child_count: null, last_scanned: null, catalogue_synced: true, server_scanned_at: null, reads: null, last_read_on: null, sync_supported: true, sync_children: null,
  plays: 1, watch_seconds: 60, last_streamed_at: null, last_played: null, ...extra});
const page = (extra = {}) => ({server_id: 2, server_name: 'Plex++', service_type: 'plex', live: true, records: 'all',
  items: [library(1, 'TV Shows', {library_type: 'show', parent_count: 693, child_count: 11286}), library(2, 'anime', {item_count: null}), library(3, 'Movies')], ...extra});
const headers = html => [...html.matchAll(/<th[^>]*>.*?<\/th>/g)].map(h => h[0].replace(/<[^>]+>/g, '').replace(/<!-- -->/g, ''));
const names = html => [...html.matchAll(/<tbody.*?<\/tbody>/gs)].flatMap(b => [...b[0].matchAll(/<tr[^>]*><td[^>]*>.*?<\/td><td[^>]*>(.*?)<\/td>/g)].map(r => r[1].replace(/<[^>]+>/g, '')));

test('server libraries table', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  const before = globalThis.localStorage;
  const store = new Map();
  globalThis.localStorage = {getItem: k => store.get(k) ?? null, setItem: (k, v) => store.set(k, String(v))};
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } globalThis.localStorage = before; delete globalThis.librariesTable; });
  const m = await load();
  m.setAccessToken('session');

  await t.test('every column, libraries A–Z, and the records it asked for', () => {
    globalThis.librariesTable = {data: page()};
    const html = m.render();
    assert.deepEqual(headers(html), ['', 'Library', 'Type', 'Items', 'Seasons / Albums', 'Episodes / Tracks', 'Last Streamed', 'Last Played', 'Plays', 'Watch Time', 'Sync']);
    // Each row's sync button is pinned to the right edge.
    assert.match(html, /<th[^>]*class="[^"]*sticky right-0[^"]*"/);
    assert.match(html, /aria-label="Sync Movies"/);
    // A type icon per library, and catalogue counts where known.
    assert.match(html, /data-icon="tv"/);
    assert.match(html, /data-icon="film"/);
    assert.match(html, /11,286/);
    assert.deepEqual(names(html), ['anime', 'Movies', 'TV Shows']);
    assert.match(html, /<th[^>]*aria-sort="ascending"[^>]*>.*?Library/);
    assert.match(html, /3 libraries • 20 items on Plex\+\+/);
    const [, , , server, records] = globalThis.librariesTable.key;
    assert.deepEqual({server, records}, {server: 2, records: 'all'});
  });

  await t.test('the last play shows what was played as an icon', () => {
    globalThis.librariesTable = {data: page({items: [library(4, 'Music', {library_type: 'artist', last_played: {title: 'Miss Me', parent_title: 'Drake', media_type: 'track', source: 'plex', poster_url: null, link: null}})]})};
    const html = m.render();
    assert.equal((html.match(/data-icon="music"/g) ?? []).length, 2, 'the library type and the track');
    assert.match(html, /Miss Me/);
  });

  await t.test('no watch time where MUM has no recordings', () => {
    globalThis.librariesTable = {data: page({live: false, service_type: 'audiobookshelf'})};
    assert.ok(!headers(m.render('audiobookshelf')).includes('Watch Time'));
  });

  await t.test('each kind of server shows only what it has', () => {
    const noSync = {sync_supported: false};
    const kavita = page({service_type: 'kavita', live: false, items: [library(1, 'Books', {...noSync, library_type: 'book', item_count: 88, server_scanned_at: '2026-11-29T00:00:45Z', reads: 11, last_read_on: '2025-08-08'})]});
    globalThis.librariesTable = {data: kavita};
    let html = m.render('kavita');
    assert.deepEqual(headers(html), ['', 'Library', 'Type', 'Series', 'Books', 'Reads', 'Last Read', 'Last Scanned'], 'no sync column where no library can sync alone');
    assert.match(html, /AT:2025-08-08/, 'the last read day is shown as a date');
    assert.match(html, /AGO:2026-11-29T00:00:45Z/);
    assert.match(html, /1 library • 88 series on Plex\+\+/);
    globalThis.librariesTable = {data: page({service_type: 'komga', live: false, items: [library(1, 'comics', {...noSync, library_type: 'comic', item_count: 12, child_count: 599})]})};
    html = m.render('komga');
    assert.deepEqual(headers(html), ['', 'Library', 'Series', 'Books']);
    assert.match(html, /599/);
    globalThis.librariesTable = {data: page({service_type: 'audiobookshelf', live: false, items: [library(1, 'Books', {...noSync, library_type: 'book', item_count: 1})]})};
    assert.deepEqual(headers(m.render('audiobookshelf')), ['', 'Library', 'Type', 'Items', 'Last Scanned', 'Last Listened', 'Last Played', 'Plays']);
    globalThis.librariesTable = {data: page({service_type: 'romm', live: false, items: [library(1, 'PlayStation 2', {...noSync, library_type: 'rom', item_count: 6}), library(2, 'Games', {...noSync, library_type: 'rom', item_count: 0})]})};
    html = m.render('romm');
    assert.deepEqual(headers(html), ['', 'Platform', 'ROMs']);
    assert.match(html, /2 platforms • 6 ROMs on Plex\+\+/);
  });

  await t.test('remembered hidden columns, never the library column', () => {
    store.set('mum.server-libraries.columns', JSON.stringify(['plays', 'library']));
    globalThis.librariesTable = {data: page()};
    const shown = headers(m.render());
    assert.ok(!shown.includes('Plays'));
    assert.equal(shown[1], 'Library');
    store.delete('mum.server-libraries.columns');
  });

  await t.test('an empty server asks for a sync', () => {
    globalThis.librariesTable = {data: page({items: []})};
    assert.match(m.render(), /No libraries yet\. Sync libraries/);
  });

  await t.test('a running sync shows its progress and holds the button', () => {
    const progress = {library: 'Movies', phase: 'items', done: 40, total: 120, current: ''};
    globalThis.librariesTable = {data: page(), tasks: [{server_id: 2, scope: 'libraries', state: 'running', progress}]};
    const html = m.render();
    assert.match(html, /40 of 120 items/);
    assert.match(html, /Syncing…/);
    assert.match(html, /<button[^>]*disabled=""[^>]*>.*?Syncing…/s);
    globalThis.librariesTable = {data: page(), tasks: [{server_id: 3, scope: 'libraries', state: 'running', progress}]};
    assert.doesNotMatch(m.render(), /Syncing…|of 120 items/, 'a sync on another server');
  });

  await t.test('a sync waiting behind another server says so', () => {
    globalThis.librariesTable = {data: page(), tasks: [{server_id: 2, scope: 'libraries', state: 'scheduled', next_run_time: new Date(Date.now() - 1000).toISOString(), progress: null}]};
    const html = m.render();
    assert.match(html, /Waiting for another server(&#x27;|')s library sync to finish/);
    assert.match(html, /Syncing…/);
    globalThis.librariesTable = {data: page(), tasks: [{server_id: 2, scope: 'libraries', state: 'scheduled', next_run_time: new Date(Date.now() + 3600000).toISOString(), progress: null}]};
    assert.doesNotMatch(m.render(), /Waiting|Syncing…/, 'the next scheduled run is an hour away');
  });

  await t.test('a row shows its own sync waiting or running', () => {
    const progress = {library: 'Movies', phase: 'items', done: 4, total: 10, current: ''};
    const scheduled = {server_id: 2, scope: 'libraries', state: 'scheduled', next_run_time: new Date(Date.now() + 3600000).toISOString(), progress: null, run_library_ids: null};
    globalThis.librariesTable = {data: page({items: [library(1, 'Movies'), library(2, 'anime', {sync_supported: false})]}), tasks: [{...scheduled, queued_library_ids: [1]}]};
    let html = m.render();
    assert.match(html, /<button[^>]*aria-label="Movies is waiting to sync"[^>]*disabled=""/);
    assert.doesNotMatch(html, /aria-label="Sync anime"/, 'a library that cannot sync alone has no button');
    assert.doesNotMatch(html, /Syncing…/, 'the server button stays free while one library waits');
    globalThis.librariesTable = {data: page({items: [library(1, 'Movies'), library(3, 'Films')]}), tasks: [{...scheduled, state: 'running', progress, queued_library_ids: [], run_library_ids: [1]}]};
    html = m.render();
    assert.match(html, /aria-label="Syncing Movies"/);
    assert.match(html, /<button[^>]*aria-label="Sync Films"(?![^>]*disabled)/, 'another library can be queued meanwhile');
    assert.match(html, /4 of 10 items/);
    globalThis.librariesTable = {data: page({items: [library(3, 'Films')]}), tasks: [{...scheduled, state: 'running', progress, queued_library_ids: [], run_library_ids: null}]};
    assert.match(m.render(), /<button[^>]*aria-label="Sync Films"[^>]*disabled=""/, 'a whole-server sync covers every row');
  });
});
