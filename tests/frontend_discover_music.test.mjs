import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const ID = '0da340a0-6ad7-4fc2-a272-6f94393a7831';
const album = (over = {}) => ({id: ID, title: 'Blonde', artist: 'Frank Ocean', type: 'Album', year: 2016, cover_url: '/api/discover/images?p=x', availability: [], ...over});

test('Music adapters', async t => {
  const a = await loadFrontend("export * from './src/lib/music';");

  await t.test('the address keeps only a known sort and a real search', () => {
    assert.deepEqual(a.musicSearch({sort: 'popular-all', q: '  frank   ocean ', junk: 1}).sort, 'popular-all');
    assert.deepEqual(a.musicSearch({sort: 'rating-desc', q: '   '}), {});
    assert.deepEqual(a.musicSearch({sort: 'popular-week'}), {});
    assert.equal(a.musicSearch({q: 1989}).q, '1989');
  });

  await t.test('a search is asked for by its words, browsing by its sort', () => {
    assert.equal(a.discoverMusicPath({}, 1), '/api/discover/music?sort=popular-week&page=1');
    assert.equal(a.discoverMusicPath({sort: 'release-asc'}, 3), '/api/discover/music?sort=release-asc&page=3');
    assert.equal(a.discoverMusicPath({sort: 'release-asc', q: 'ok computer'}, 2), '/api/discover/music?query=ok+computer&page=2');
  });

  await t.test('answers are read strictly', () => {
    const page = {page: 1, total_pages: 2, results: [album()]};
    assert.deepEqual(a.parseDiscoverAlbums(page), page);
    for (const bad of [{id: '603'}, {title: ''}, {cover_url: 'https://example.com/x.jpg'}, {year: 12}, {availability: null}])
      assert.throws(() => a.parseDiscoverAlbums({...page, results: [album(bad)]}), /Invalid album/);
    const details = album({kinds: ['Live'], release_date: '2016-08-20', genres: ['r&b'], label: 'Boys Don’t Cry', tracks: [{disc: 1, position: 1, title: 'Nikes', duration_ms: 314000, artist: ''}]});
    assert.deepEqual(a.parseDiscoverAlbum(details), details);
    assert.throws(() => a.parseDiscoverAlbum({...details, tracks: [{disc: 0, position: 1, title: 'x', duration_ms: null, artist: ''}]}), /Invalid track/);
  });

  await t.test('lengths read like a music player', () => {
    assert.equal(a.trackLength(314000), '5:14');
    assert.equal(a.trackLength(3727000), '1:02:07');
    assert.equal(a.trackLength(59700), '1:00');
    const track = (duration_ms) => ({disc: 1, position: 1, title: 'x', duration_ms, artist: ''});
    assert.equal(a.describeTracks([track(1800000), track(1860000)]), '2 tracks · 1 hr 1 min');
    assert.equal(a.describeTracks([track(3600000)]), '1 track · 1 hr');
    assert.equal(a.describeTracks([track(60000), track(null)]), '2 tracks');
    assert.equal(a.describeTracks([]), null);
  });

  await t.test('tracks are grouped by disc', () => {
    const track = (disc, position) => ({disc, position, title: 'x', duration_ms: null, artist: ''});
    assert.deepEqual(a.albumDiscs([track(1, 1), track(1, 2), track(2, 1)]).map((d) => [d.disc, d.tracks.length]), [[1, 2], [2, 1]]);
  });
});

test('Music screens', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.music; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverMusicPage} from './src/pages/DiscoverMusicPage';import {DiscoverAlbumPage} from './src/pages/DiscoverAlbumPage';
export const music=()=>renderToString(React.createElement(DiscoverMusicPage));export const album=()=>renderToString(React.createElement(DiscoverAlbumPage));
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /hooks\/useDiscover$|contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{'aria-label':p['aria-label'],'data-to':p.to},p.children);export const useSearch=()=>globalThis.music.search;export const useParams=()=>globalThis.music.params;export const useNavigate=()=>()=>{};export const useLocation=()=>({pathname:'/'});"
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:false,hasPermission:()=>false});'
      : 'export const useDiscoverMusic=()=>globalThis.music.list;export const useDiscoverAlbum=()=>globalThis.music.one;export const useDiscoverDetails=()=>({});',
  }});
  const list = {albums: [album({availability: [{server: 'Home', service_type: 'plex', color: '', library: 'Music', link: null, is_4k: false}]}), album({id: ID.replace('0da', '1da'), title: 'Bare', year: null, cover_url: null, type: 'EP'})], loading: false, loadingMore: false, hasMore: false, loadMore() {}, retry() {}};

  await t.test('albums show in one grid with their type and where they are', () => {
    globalThis.music = {search: {}, list};
    const html = m.music();
    assert.match(html, /aria-label="Blonde by Frank Ocean \(2016\)"/);
    assert.match(html, /aria-label="On Home"/);
    assert.match(html, />EP</);
    assert.match(html, />No cover</);
    assert.match(html, /aria-label="Sort by"/);
    assert.match(html, /placeholder="Search albums and artists"/);
  });

  await t.test('a search has no sort and says when nothing is found', () => {
    globalThis.music = {search: {q: 'zzz'}, list: {...list, albums: []}};
    const html = m.music();
    assert.doesNotMatch(html, /aria-label="Sort by"/);
    assert.match(html, /Nothing found for “zzz”/);
  });

  await t.test('an album page lists its tracks', () => {
    globalThis.music = {params: {albumId: ID}, one: {loading: false, album: {...album(), kinds: ['Live'], release_date: null, genres: ['soul'], label: '', tracks: [{disc: 1, position: 1, title: 'Nikes', duration_ms: 314000, artist: ''}, {disc: 2, position: 1, title: 'Ivy', duration_ms: null, artist: 'Guest'}]}}};
    const html = m.album();
    for (const want of [/Nikes/, />5:14</, /Disc <!-- -->2/, />Guest</, /Album, Live/, /Not on any media server yet/]) assert.match(html, want);
  });

  await t.test('a wrong address says there is no such album', () => {
    globalThis.music = {params: {albumId: '603'}, one: {loading: false}};
    assert.match(m.album(), /There is no such album/);
  });
});
