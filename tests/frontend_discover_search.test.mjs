import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const title = (n, over = {}) => ({media_type: 'movie', tmdb_id: n, title: `Title ${n}`, year: 2020, overview: '', poster_url: null, availability: [], request: null, blocked: false, ...over});
const album = (n, over = {}) => ({id: `0da340a0-6ad7-4fc2-a272-${String(n).padStart(12, '0')}`, title: `Album ${n}`, artist: `Artist ${n}`, type: 'Album', year: 2016, cover_url: null, availability: [], request: null, blocked: false, ...over});
const many = (make, count) => Array.from({length: count}, (_, i) => make(i + 1));

test('Mixed search results', async t => {
  const a = await loadFrontend("export * from './src/lib/discoverSearch';export {discoverSearchPath} from './src/lib/discover';");
  const mix = (titles, albums, more = {}) => a.mixResults({titles, albums, moreTitles: false, albumsToCome: false, ...more})
    .map(r => r.kind === 'title' ? `t${r.title.tmdb_id}` : r.kind === 'album' ? `a${Number(r.album.id.slice(-12))}` : 'wait').join(' ');

  await t.test('an album follows the first of every two titles, best matches first', () => {
    assert.equal(mix(many(title, 6), many(album, 3)), 't1 a1 t2 t3 a2 t4 t5 a3 t6');
  });

  await t.test('albums on their way hold their places, so posters stay put', () => {
    const waiting = mix(many(title, 6), [], {albumsToCome: true});
    assert.equal(waiting, 't1 wait t2 t3 wait t4 t5 wait t6');
    assert.equal(mix(many(title, 6), many(album, 3)).replace(/a\d/g, 'wait'), waiting);
  });

  await t.test('posters close up when there are no albums, or too few', () => {
    assert.equal(mix(many(title, 4), []), 't1 t2 t3 t4');
    assert.equal(mix(many(title, 6), many(album, 1)), 't1 a1 t2 t3 t4 t5 t6');
  });

  await t.test('albums left over follow the last title, but wait for titles still to come', () => {
    assert.equal(mix(many(title, 2), many(album, 4)), 't1 a1 t2 a2 a3 a4');
    assert.equal(mix(many(title, 2), many(album, 4), {moreTitles: true}), 't1 a1 t2');
    assert.equal(mix([], many(album, 2)), 'a1 a2');
    assert.equal(mix([], [], {albumsToCome: true}), '');
  });

  await t.test('the next albums are due once the titles would run past them', () => {
    assert.equal(a.albumsNeeded(20), 10);
    assert.equal(a.albumsNeeded(41), 21);
  });

  await t.test('the address keeps a search and what it is for', () => {
    assert.deepEqual(a.discoverSearchAddress({q: ' heart of gold ', type: 'tv', junk: 1}), {q: 'heart of gold', type: 'tv'});
    assert.deepEqual(a.discoverSearchAddress({q: 'x', type: 'all'}), {q: 'x'});
    assert.deepEqual(a.discoverSearchAddress({q: 'x', type: 'book'}), {q: 'x'});
    assert.deepEqual(a.discoverSearchAddress({type: 'album'}), {}, 'a tab means nothing without a search');
  });

  await t.test('one type is asked for by name', () => {
    assert.equal(a.discoverSearchPath('up', 2), '/api/discover/search?query=up&page=2');
    assert.equal(a.discoverSearchPath('up', 1, 'tv'), '/api/discover/search?query=up&page=1&type=tv');
  });
});

test('Discover search screen', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.found; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverPage} from './src/pages/DiscoverPage';
export const render=()=>renderToString(React.createElement(DiscoverPage));
`, {mock: {
    filter: s => s === '@tanstack/react-router' || s === '../components' || /hooks\/useDiscover$|contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{'aria-label':p['aria-label'],'data-to':p.to},p.children);export const useSearch=()=>globalThis.found.search;export const useNavigate=()=>()=>{};export const useLocation=()=>({pathname:'/'});"
      : s === '../components' ? "import React from 'react';export const PageHeader=p=>React.createElement('header',null,p.description);"
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:false,hasPermission:()=>false});'
      : 'export const useDiscoverDetails=()=>({});const asked=(name,q)=>{(globalThis.found.asked??=[]).push([name,q]);};export const useDiscoverList=()=>({titles:[]});export const useDiscoverSearchPages=(q,type)=>{asked("titles",[q,type]);return q?globalThis.found.titles:globalThis.found.none;};export const useDiscoverMusic=q=>{asked("music",q);return q?globalThis.found.music:globalThis.found.none;};',
  }});
  const none = {loading: false, loadingMore: false, hasMore: false, retries: 0, loadMore() {}, retry() {}};
  const show = (search, titles = {}, music = {}) => {
    globalThis.found = {search, none, titles: {...none, titles: many(title, 4), source: 'tmdb', ...titles}, music: {...none, albums: many(album, 2), ...music}};
    return m.render();
  };
  const order = html => [...html.matchAll(/aria-label="((?:Title|Album) \d)/g)].map(x => x[1]);

  await t.test('All mixes movies, shows and albums, with the album named under its cover', () => {
    const html = show({q: 'gold'});
    assert.deepEqual(order(html), ['Title 1', 'Album 1', 'Title 2', 'Title 3', 'Album 2', 'Title 4']);
    assert.match(html, /placeholder="Search Discover"/);
    for (const tab of ['All', 'Movies', 'TV Shows', 'Music']) assert.match(html, new RegExp(`role="tab"[^>]*aria-label="${tab}"|aria-label="${tab}"[^>]*role="tab"`));
    assert.match(html, /<span[^>]*>Album 1<\/span><span[^>]*>Artist 1<\/span><span[^>]*>2016<\/span>/);
    assert.match(html, /TMDB API/);
    assert.match(html, /MusicBrainz/);
  });

  await t.test('movies and shows show while the albums load', () => {
    const html = show({q: 'gold'}, {}, {albums: undefined, loading: true});
    assert.deepEqual(order(html), ['Title 1', 'Title 2', 'Title 3', 'Title 4']);
    assert.equal(html.match(/data-slot="album-loading"/g).length, 2);
  });

  await t.test('a failed music search leaves the rest alone and can be tried again', () => {
    const html = show({q: 'gold'}, {}, {albums: undefined, error: Error('MusicBrainz is busy')});
    assert.deepEqual(order(html), ['Title 1', 'Title 2', 'Title 3', 'Title 4']);
    assert.doesNotMatch(html, /album-loading/);
    assert.match(html, /Music can’t be searched right now\./);
    assert.match(html, />Try again</);
  });

  await t.test('albums still show when movies and shows cannot be searched', () => {
    const html = show({q: 'gold'}, {titles: undefined, error: Error('No TMDB')});
    assert.deepEqual(order(html), ['Album 1', 'Album 2']);
    assert.match(html, /Movies and shows can’t be searched right now\./);
  });

  await t.test('one message when nothing is found, only after both have answered', () => {
    assert.match(show({q: 'zzz'}, {titles: []}, {albums: []}), /Nothing found for “zzz”\./);
    const waiting = show({q: 'zzz'}, {titles: []}, {albums: undefined, loading: true, retries: 2});
    assert.doesNotMatch(waiting, /Nothing found/);
    assert.match(waiting, /Still searching…/);
  });

  await t.test('each tab asks only for its own kind', () => {
    show({q: 'gold', type: 'tv'});
    assert.deepEqual(globalThis.found.asked, [['titles', ['gold', 'tv']], ['music', null]]);
    const html = show({q: 'gold', type: 'album'});
    assert.deepEqual(globalThis.found.asked, [['titles', [null, undefined]], ['music', {q: 'gold'}]]);
    assert.deepEqual(order(html), ['Album 1', 'Album 2']);
    assert.match(html, /aspect-square/);
    assert.doesNotMatch(html, /font-semibold">Album 1</, 'the Music tab looks like the Music page');
    show({q: 'gold'});
    assert.deepEqual(globalThis.found.asked, [['titles', ['gold', undefined]], ['music', {q: 'gold'}]]);
  });

  await t.test('without a search there are no tabs', () => {
    const html = show({});
    assert.doesNotMatch(html, /role="tab"/);
    assert.match(html, /movies, shows and music/);
  });
});
