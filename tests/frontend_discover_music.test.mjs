import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const ID = '0da340a0-6ad7-4fc2-a272-6f94393a7831';
const album = (over = {}) => ({id: ID, title: 'Blonde', artist: 'Frank Ocean', type: 'Album', year: 2016, cover_url: '/api/discover/images?p=x', availability: [], request: null, blocked: false, ...over});

test('Music adapters', async t => {
  const a = await loadFrontend("export * from './src/lib/music';");

  await t.test('the address keeps only a known sort and a real search', () => {
    assert.deepEqual(a.musicSearch({sort: 'popular-all', q: '  frank   ocean ', junk: 1}).sort, 'popular-all');
    assert.deepEqual(a.musicSearch({sort: 'rating-desc', q: '   '}), {});
    assert.deepEqual(a.musicSearch({sort: 'popular-week'}), {});
    assert.equal(a.musicSearch({q: 1989}).q, '1989');
  });

  await t.test('the filters are kept beside the sort and the search, and sent with both', () => {
    const query = {sort: 'popular-all', types: ['album', 'ep'], genres: ['k-pop', 'r&b']};
    assert.deepEqual(a.musicSearch(query), query);
    assert.deepEqual(a.musicSearch({types: ['single', 'ep', 'ep'], genres: ['Rock', ' ', 'a,b', 7, 'x'.repeat(61)]}), {types: ['ep']});
    assert.deepEqual(a.musicSearch({types: [], genres: 'rock'}), {});
    assert.equal(a.musicSearch({genres: Array.from({length: 12}, (_, i) => `genre ${i}`)}).genres.length, 10);
    assert.equal(a.discoverMusicPath(query, 1), '/api/discover/music?sort=popular-all&types=album%2Cep&genres=k-pop%2Cr%26b&page=1');
    assert.equal(a.discoverMusicPath({q: 'x', genres: ['soul']}, 2), '/api/discover/music?query=x&genres=soul&page=2');
    assert.equal(a.countMusicFilters(query), 4);
    const hiding = {genres: ['soul'], exclude_genres: ['pop', 'soul']};
    assert.deepEqual(a.musicSearch(hiding), {genres: ['soul'], exclude_genres: ['pop']}, 'a genre is shown or hidden, not both');
    assert.equal(a.discoverMusicPath({exclude_genres: ['r&b']}, 1), '/api/discover/music?sort=popular-week&exclude_genres=r%26b&page=1');
    assert.equal(a.countMusicFilters({exclude_genres: ['pop']}), 1);
    assert.equal(a.countMusicFilters({sort: 'popular-all'}), 0);
  });

  await t.test('the years are kept as they are asked for', () => {
    for (const years of ['1990-1999', '2026-', '-1949']) {
      assert.deepEqual(a.musicSearch({years}), {years});
      assert.equal(a.spanYears(a.yearsSpan(years)), years);
    }
    for (const years of ['-', '1999-1990', '1990', 'x-', 1990, '1500-', '-9999']) assert.deepEqual(a.musicSearch({years}), {}, String(years));
    assert.deepEqual(a.yearsSpan('1990-'), {from: '1990-01-01'});
    assert.equal(a.spanYears({}), undefined);
    assert.equal(a.discoverMusicPath({genres: ['rock'], years: '1990-1999'}, 1), '/api/discover/music?sort=popular-week&genres=rock&years=1990-1999&page=1');
    assert.equal(a.countMusicFilters({years: '1990-1999'}), 1);
  });

  await t.test('a genre’s rows are read strictly', () => {
    const row = {id: '1990s', title: '90s rock', browse: {genres: 'rock', sort: 'popular-all', years: '1990-1999', junk: 'x'}, results: [album()]};
    const read = a.parseMusicGenreRows({genre: 'rock', rows: [row], complete: false});
    assert.deepEqual(read, {rows: [{...row, browse: {sort: 'popular-all', genres: ['rock'], years: '1990-1999'}}], complete: false});
    for (const bad of [{}, {rows: [row]}, {rows: [{...row, browse: null}], complete: true}, {rows: [{...row, results: [{}]}], complete: true}]) assert.throws(() => a.parseMusicGenreRows(bad), /Invalid/);
    assert.equal(a.musicGenreRowsPath('r&b'), '/api/discover/music/genres/r%26b/rows');
    assert.deepEqual(['hip hop', 'Rock', 'a,b', ''].map(a.readMusicGenre), ['hip hop', null, null, null]);
    assert.ok(!a.GENRES_WITH_PAGE.includes('latin') && a.GENRES_WITH_PAGE.includes('rock'));
  });

  await t.test('typing finds genres, those that start with it first', () => {
    assert.deepEqual(a.findGenres(['acid jazz', 'jazz', 'jazz fusion', 'rock'], ' Jazz ', ['jazz']), ['jazz fusion', 'acid jazz']);
    assert.deepEqual(a.findGenres(['rock'], ' ', []), []);
    assert.deepEqual(['trip hop', 'r&b'].map(a.genreName), ['Trip hop', 'R&B']);
    assert.deepEqual(['trip hop', 'r&b', 'k-pop'].map(a.musicGenreTitle), ['Trip Hop Albums', 'R&B Albums', 'K-pop Albums']);
  });

  await t.test('an artist’s card says what they are or play', () => {
    const role = over => a.artistRole({member: true, type: 'Person', instruments: [], former: false, ...over});
    assert.equal(role({member: false, type: 'Group'}), 'Group');
    assert.equal(role({member: false}), 'Artist');
    assert.equal(role({member: false, type: ''}), 'Artist');
    assert.equal(role({instruments: ['drums', 'keyboard']}), 'Drums, keyboard');
    assert.equal(role({}), 'Member');
    assert.equal(role({former: true}), 'Former member');
    assert.equal(role({former: true, instruments: ['guitar']}), 'Guitar · Former member');
  });

  await t.test('artists, their albums and the genres are read strictly', async t => {
    const real = globalThis.fetch;
    t.after(() => { globalThis.fetch = real; delete globalThis.window; });
    globalThis.window = {location: {origin: 'http://localhost'}};
    let data;
    globalThis.fetch = async () => Response.json({data});
    const person = {id: ID, name: 'Beth Gibbons', member: true, type: 'Person', instruments: ['lead vocals'], former: false, photo_url: null};
    data = {artists: [person], complete: false};
    assert.deepEqual(await a.fetchAlbumArtists('/x'), data);
    for (const bad of [{id: '1'}, {name: ''}, {member: 'yes'}, {instruments: null}, {photo_url: 'https://example.com/x.jpg'}]) {
      data = {artists: [{...person, ...bad}], complete: true};
      await assert.rejects(a.fetchAlbumArtists('/x'), /Invalid artist/);
    }
    data = {artist: 'Portishead', results: [album()]};
    assert.deepEqual(await a.fetchMoreAlbums('/x'), data);
    data = {artist: 5, results: []};
    await assert.rejects(a.fetchMoreAlbums('/x'), /Invalid albums/);
    data = {genres: ['trip hop', 'a,b', 4]};
    assert.deepEqual(await a.fetchMusicGenres('/x'), ['trip hop']);
    data = {};
    await assert.rejects(a.fetchMusicGenres('/x'), /Invalid genres/);
  });

  await t.test('a search is asked for by its words, browsing by its sort', () => {
    assert.equal(a.discoverMusicPath({}, 1), '/api/discover/music?sort=popular-week&page=1');
    assert.equal(a.discoverMusicPath({sort: 'release-asc'}, 3), '/api/discover/music?sort=release-asc&page=3');
    assert.equal(a.discoverMusicPath({sort: 'release-asc', q: 'ok computer'}, 2), '/api/discover/music?query=ok+computer&page=2');
  });

  await t.test('answers are read strictly', () => {
    const page = {page: 1, total_pages: 2, results: [album()]};
    assert.deepEqual(a.parseDiscoverAlbums(page), page);
    for (const bad of [{id: '603'}, {title: ''}, {cover_url: 'https://example.com/x.jpg'}, {year: 12}, {availability: null}, {blocked: 'no'}, {request: {status: 'lost'}}])
      assert.throws(() => a.parseDiscoverAlbums({...page, results: [album(bad)]}), /^Error: Invalid (album|request state)$/);
    const details = album({kinds: ['Live'], release_date: '2016-08-20', genres: ['r&b'], label: 'Boys Don’t Cry', blocked_reason: null, tracks: [{disc: 1, position: 1, title: 'Nikes', duration_ms: 314000, artist: ''}]});
    assert.deepEqual(a.parseDiscoverAlbum(details), details);
    assert.throws(() => a.parseDiscoverAlbum({...details, tracks: [{disc: 0, position: 1, title: 'x', duration_ms: null, artist: ''}]}), /Invalid track/);
    assert.equal(a.parseDiscoverAlbum({...details, blocked: true, blocked_reason: 'No'}).blocked_reason, 'No');
    assert.throws(() => a.parseDiscoverAlbum({...details, blocked_reason: 'No'}), /Invalid album/);
  });

  await t.test('a search is repeated while MusicBrainz is busy, as long as it is wanted', async t => {
    const page = {page: 1, total_pages: 1, results: [album()]};
    const real = globalThis.fetch;
    t.after(() => { globalThis.fetch = real; delete globalThis.window; });
    globalThis.window = {location: {origin: 'http://localhost'}};
    let answers = [];
    let asked = 0;
    const fail = code => ({status: 503, body: {error: {code, message: 'Not now'}}});
    globalThis.fetch = async () => { const next = answers[Math.min(asked++, answers.length - 1)]; return new Response(JSON.stringify(next.body), {status: next.status}); };
    const run = async (list, wanted = () => true) => {
      answers = list; asked = 0;
      const retries = [];
      try { return {found: await a.searchAlbums('/api/discover/music?query=x', n => retries.push(n), wanted, 0), retries, asked}; }
      catch (error) { return {error: error.message, retries, asked}; }
    };
    const busy = fail('MUSIC_BUSY'), good = {status: 200, body: {data: page}};
    assert.deepEqual(await run([busy, busy, good]), {found: page, retries: [1, 2], asked: 3});
    assert.deepEqual(await run([good]), {found: page, retries: [], asked: 1});
    assert.deepEqual(await run([fail('MUSIC_UNAVAILABLE')]), {error: 'Not now', retries: [], asked: 1});
    assert.equal((await run([busy])).asked, 16, 'it gives up in the end');
    assert.deepEqual(await run([busy], () => false), {error: 'Not now', retries: [], asked: 1}, 'another search took its place');
    let left = 1;
    assert.deepEqual(await run([busy], () => left-- > 0), {error: 'Not now', retries: [1], asked: 1}, 'left during the pause');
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
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverMusicPage} from './src/pages/DiscoverMusicPage';import {DiscoverAlbumPage} from './src/pages/DiscoverAlbumPage';import {MusicFilters} from './src/components/discover/MusicFilters';import {DiscoverMusicGenrePage} from './src/pages/DiscoverMusicGenrePage';
export const genre=()=>renderToString(React.createElement(DiscoverMusicGenrePage)).replaceAll('<!-- -->','');
export const music=()=>renderToString(React.createElement(DiscoverMusicPage));export const album=()=>renderToString(React.createElement(DiscoverAlbumPage));export const filters=query=>renderToString(React.createElement(MusicFilters,{query,open:true,onOpenChange(){},onApply(){}}));
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /hooks\/(useDiscover|useIssues|useRequestReview|useRequests)$|contexts\/(Auth|Alert)Context$|hooks\/useRequestAllowance$|components\/ui\/sheet$|\/FiltersDialog$/.test(s),
    module: s => /FiltersDialog$/.test(s) ? "import React from 'react';export const FiltersDialog=p=>React.createElement('div',null,p.tabs.find(t=>t.id==='genres').content);export const SortChoices=()=>null;" : s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{'aria-label':p['aria-label'],'data-to':p.to+(p.params?.genre??''),'data-search':p.search?JSON.stringify(p.search):undefined,'data-state':p.state?JSON.stringify(p.state):undefined},p.children);export const useSearch=()=>globalThis.music.search;export const useParams=()=>globalThis.music.params;export const useNavigate=()=>()=>{};export const useLocation=o=>{const l={pathname:'/',state:globalThis.music.visit??{}};return o?.select?o.select(l):l};"
      : /sheet$/.test(s) ? "import React from 'react';const Box=(p)=>React.createElement('div',null,p.children);export const Sheet=Box,SheetContent=Box,SheetHeader=Box,SheetTitle=Box,SheetDescription=Box,SheetClose=Box,SheetFooter=Box,SheetTrigger=Box;"
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:!!globalThis.music.admin,session:{feature_flags:{discover:true,request_music:globalThis.music.takes!==false}},hasPermission:p=>!!globalThis.music.admin||(globalThis.music.may??[]).includes(p),hasAnyPermission:(...p)=>p.some(x=>(globalThis.music.may??[]).includes(x))});'
      : /AlertContext$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
      : /useRequestAllowance$/.test(s) ? 'export const useRequestAllowance=on=>on?globalThis.music.allowance:undefined;'
      : /useIssues$/.test(s) ? 'export const useIssueList=filter=>({issues:filter?.album_id?globalThis.music.issues:undefined});export const useRefreshIssues=()=>()=>{};'
      : /useRequestReview$/.test(s) ? 'export const useTitleRequests=()=>[];export const useRequestArrPage=()=>({});export const useRefreshRequestReview=()=>()=>{};'
      : /useRequests$/.test(s) ? 'export const useRefreshRequests=()=>()=>{};'
      : 'export const useDiscoverMusic=q=>(globalThis.music.asked=q,globalThis.music.list);export const useMusicGenreRows=()=>globalThis.music.rows;export const useDiscoverGenres=()=>({});export const useGenrePictures=()=>undefined;export const useDiscoverAlbum=()=>globalThis.music.one;export const useDiscoverDetails=()=>({});export const useMusicGenrePictures=()=>undefined;export const useMusicGenres=()=>({});export const useAlbumArtists=()=>globalThis.music.artists??{};export const useMoreAlbums=()=>({more:globalThis.music.more});',
  }});
  const list = {albums: [album({availability: [{server: 'Home', service_type: 'plex', color: '', library: 'Music', link: null, is_4k: false}]}), album({id: ID.replace('0da', '2da'), title: 'Endless', request: {status: 'pending', seasons: [], mine: false, following: false}}), album({id: ID.replace('0da', '1da'), title: 'Bare', year: null, cover_url: null, type: 'EP'})], loading: false, loadingMore: false, hasMore: false, loadMore() {}, retry() {}};

  await t.test('albums show in one grid with their type and where they are', () => {
    globalThis.music = {search: {}, list};
    const html = m.music();
    assert.match(html, /aria-label="Blonde by Frank Ocean \(2016\)"/);
    assert.match(html, /aria-label="On Home"/);
    assert.match(html, />EP</);
    assert.match(html, /aria-label="Waiting for approval\."/);
    assert.match(html, />No cover</);
    assert.match(html, /placeholder="Search albums and artists"/);
  });

  await t.test('the genres are above all albums until something is searched or filtered', () => {
    globalThis.music = {search: {sort: 'popular-all'}, list};
    const html = m.music();
    assert.match(html, /Browse by genre.*data-to="[^"]*genre\/\$genrer&amp;b".*All albums/s);
    assert.doesNotMatch(html, />Reggae<|>Latin</);
    for (const search of [{q: 'x'}, {genres: ['soul']}, {years: '1990-1999'}]) {
      globalThis.music = {search, list};
      assert.doesNotMatch(m.music(), /Browse by genre|All albums/);
    }
  });

  await t.test('a genre’s page has its rows, then all of it', () => {
    const rows = [{id: 'new', title: 'New and popular', browse: {sort: 'popular-year', genres: ['rock'], years: '2026-'}, results: [album({title: 'Fresh'})]}, {id: '1990s', title: '90s rock', browse: {sort: 'popular-all', genres: ['rock'], years: '1990-1999'}, results: [album({title: 'Old'})]}];
    globalThis.music = {search: {}, params: {genre: 'rock'}, list, rows: {rows, more: false}};
    const html = m.genre();
    assert.match(html, /<h1[^>]*>Rock Albums<.*Search Rock Albums.*New and popular.*Fresh.*90s rock.*Old.*All Rock Albums.*Endless/s);
    assert.match(html, /data-search="[^"]*1990-1999[^"]*"[^>]*>See all|aria-label="See all: 90s rock"[^>]*data-search="[^"]*1990-1999/);
    assert.match(html, /data-state="[^"]*filtering/);
    assert.deepEqual(globalThis.music.asked, {genres: ['rock']});
    assert.doesNotMatch(html, /minute or two/);
    globalThis.music.rows = {rows: rows.slice(0, 1), more: true};
    assert.match(m.genre(), /Loading more rows\. This can take a minute or two/);
    globalThis.music.rows = {more: false, error: Error('Not now')};
    assert.match(m.genre(), /The rows can’t be shown.*Not now.*All Rock Albums/s);
  });

  await t.test('a search on a genre’s page stays inside it', () => {
    globalThis.music = {search: {q: 'blonde'}, params: {genre: 'r&b'}, list: {...list, albums: []}, rows: {more: true}};
    const html = m.genre();
    assert.deepEqual(globalThis.music.asked, {q: 'blonde', genres: ['r&b']});
    assert.match(html, /Nothing found for “blonde” in R&amp;B Albums\..*Search all music/s);
    assert.doesNotMatch(html, /Loading/);
    globalThis.music = {search: {}, params: {genre: 'a,b'}};
    assert.match(m.genre(), /There is no such genre/);
  });

  await t.test('a search says when nothing is found', () => {
    globalThis.music = {search: {q: 'zzz'}, list: {...list, albums: []}};
    const html = m.music();
    assert.match(html, /Nothing found for “zzz”/);
  });

  await t.test('the Filters button counts what is on, while searching too', () => {
    globalThis.music = {search: {}, list};
    assert.match(m.music(), /aria-label="Filters"/);
    globalThis.music = {search: {q: 'zzz', types: ['ep'], genres: ['soul']}, list: {...list, albums: []}};
    const html = m.music();
    assert.match(html, /aria-label="Filters, 2 Active Filters"/);
    assert.match(html, /No albums match these filters\./);
    assert.doesNotMatch(html, /no genre yet/);
    globalThis.music = {search: {sort: 'release-desc', genres: ['soul']}, list};
    assert.match(m.music(), /Most new albums have no genre yet/);
  });

  await t.test('the common genres have cards, and so do others while they are picked', () => {
    const html = m.filters({genres: ['k-pop', 'trip hop'], exclude_genres: ['zouk']}).replaceAll('<!-- -->', '');
    for (const want of [/aria-label="R&amp;B"/, /aria-label="K-pop, shown"/, /aria-label="Trip hop, shown"/, /aria-label="Zouk, hidden"/, /placeholder="Search genres, like trip hop"/]) assert.match(html, want);
    assert.doesNotMatch(html, /genres can be picked/);
    assert.match(m.filters({genres: Array.from({length: 10}, (_, i) => `genre ${i}`)}).replaceAll('<!-- -->', ''), /Up to 10 genres can be picked/);
  });

  await t.test('a search says it is still going on and counts the retries', () => {
    const waiting = {...list, albums: undefined, loading: true, retries: 0};
    globalThis.music = {search: {q: 'blonde'}, list: waiting};
    const first = m.music();
    assert.match(first, />Searching…</);
    assert.doesNotMatch(first, /Retry \d/);
    globalThis.music = {search: {q: 'blonde'}, list: {...waiting, retries: 3, error: Error('Not now')}};
    const html = m.music();
    assert.match(html, />Still searching…</);
    assert.match(html, /text-muted-foreground[^>]*>Retry 3</);
    assert.doesNotMatch(html, /Music can’t be shown/, 'an earlier failure is not shown while searching');
    globalThis.music = {search: {}, list: waiting};
    assert.doesNotMatch(m.music(), /earching…/, 'browsing has no search to wait for');
  });

  await t.test('an album page lists its tracks', () => {
    globalThis.music = {params: {albumId: ID}, one: {loading: false, album: {...album(), kinds: ['Live'], release_date: null, genres: ['soul'], label: '', tracks: [{disc: 1, position: 1, title: 'Nikes', duration_ms: 314000, artist: ''}, {disc: 2, position: 1, title: 'Ivy', duration_ms: null, artist: 'Guest'}]}}};
    const html = m.album();
    for (const want of [/Nikes/, />5:14</, /Disc <!-- -->2/, />Guest</, /Album, Live/, /Not on any media server yet/]) assert.match(html, want);
  });

  const requestButton = />Request<\/button>/;
  const page = (over, state = {}) => {
    globalThis.music = {params: {albumId: ID}, may: ['request_music'], ...state, one: {loading: false, album: {...album(), kinds: [], release_date: null, genres: [], label: '', tracks: [], ...over}}};
    return m.album();
  };
  await t.test('an album page shows its artist like a cast, then their other albums', () => {
    assert.doesNotMatch(page({}), />Artist</, 'nobody is known');
    assert.match(page({}, {artists: {loading: true}}), />Artist</, 'the row waits for the first answer');
    const people = [{id: '1', name: 'Portishead', member: false, type: 'Group', instruments: [], former: false, photo_url: null}, {id: '2', name: 'Beth Gibbons', member: true, type: 'Person', instruments: ['lead vocals'], former: false, photo_url: '/api/discover/images?p=y'}];
    const html = page({}, {artists: {artists: people}, more: {artist: 'Portishead', results: [album({title: 'Third'})]}});
    for (const want of [/>Artist</, /title="Portishead · Group"/, /title="Beth Gibbons · Lead vocals"/, /More by Portishead/, /aria-label="Third by Frank Ocean \(2016\)"/]) assert.match(html, want);
    assert.ok(html.indexOf('Beth Gibbons') < html.indexOf('More by Portishead'));
    assert.match(page({}, {artists: {artists: [people[0], {...people[0], id: '3', name: 'Low'}]}}), />Artists</);
    assert.doesNotMatch(page({}, {more: {artist: 'Portishead', results: []}}), /More by/);
  });

  await t.test('an album can be requested by those who may, once', () => {
    assert.match(page({}), requestButton);
    assert.doesNotMatch(page({}, {may: ['request_movies']}), requestButton);
    assert.doesNotMatch(page({}, {takes: false}), requestButton, 'no Lidarr app takes requests');
    assert.doesNotMatch(page({availability: [{server: 'Home', service_type: 'plex', color: '', library: 'Music', link: null, is_4k: false}]}), requestButton);
    const requested = page({request: {status: 'pending', seasons: [], mine: false, following: false}});
    assert.doesNotMatch(requested, requestButton);
    assert.match(requested, />Pending</);
    assert.match(requested, /aria-label="Request progress"/);
    assert.match(requested, /aria-current="step" title="Waiting for approval\."/, 'the step says what it means');
    assert.doesNotMatch(requested, /by you|following/, 'someone else’s request doesn’t say whose it is');
    assert.match(page({request: {status: 'pending', seasons: [], mine: true, following: false}}), />by you</);
    assert.doesNotMatch(page({}), /Request progress/, 'nothing was asked for');
  });

  await t.test('an album page says how many album requests are left', () => {
    const allowance = {exempt: false, movies: null, seasons: null, albums: {limit: 2, days: 7, used: 2}};
    const html = page({}, {allowance});
    assert.match(html, /No album requests left; 2 every 7 days/);
    assert.match(html, /disabled=""[^>]*>.*Request<\/button>/);
  });

  await t.test('people with Block Titles can block an album, and see why one is blocked', () => {
    assert.doesNotMatch(page({}), /Block requests/);
    assert.match(page({}, {may: ['block_titles']}), /aria-label="Block requests"/);
    assert.match(page({}, {admin: true}), /aria-label="Block requests"/);
    const blocked = page({blocked: true, blocked_reason: 'Not here'}, {admin: true});
    assert.match(blocked, />Blocked</);
    assert.match(blocked, /Blocked from requests: Not here\. Members don’t see it\./);
    assert.match(blocked, />Unblock<\/button>/);
    assert.doesNotMatch(blocked, requestButton);
    globalThis.music = {search: {}, admin: true, list: {...list, albums: [album({blocked: true})]}};
    assert.match(m.music(), /aria-label="Blocked from requests"/);
  });

  await t.test('problems are reported for an album on a media server', () => {
    const availability = [{server: 'Home', service_type: 'plex', color: '', library: 'Music', link: null, is_4k: false}];
    assert.match(page({availability}, {may: ['report_issues']}), /aria-label="Report a problem"/);
    assert.doesNotMatch(page({availability}, {may: []}), /Report a problem/);
    assert.doesNotMatch(page({}, {may: ['report_issues']}), /Report a problem/);
  });

  await t.test('a wrong address says there is no such album', () => {
    globalThis.music = {params: {albumId: '603'}, one: {loading: false}};
    assert.match(m.album(), /There is no such album/);
  });
});
