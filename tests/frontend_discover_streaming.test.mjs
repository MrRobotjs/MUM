import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('Popular on streaming', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } for (const k of ['services', 'ranking', 'address', 'searched', 'browsed', 'topic', 'found', 'genres', 'genrePage', 'params', 'visit', 'browses', 'newTitles']) delete globalThis[k]; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverBrowse} from './src/components/discover/DiscoverBrowse';import {DiscoverGenrePage} from './src/pages/DiscoverGenrePage';
export const renderGenre=(type)=>renderToString(React.createElement(DiscoverGenrePage,{type})).replaceAll('<!-- -->','');
export * from './src/lib/streamingServices';
import {SearchExamples} from './src/components/discover/SearchExamples';export {describeTitles,SEARCH_EXAMPLES,GENRE_SEARCH_EXAMPLES} from './src/lib/describedTitles';
export const renderExamples=(examples)=>renderToString(React.createElement(SearchExamples,{id:'hint',examples,onPick(){}}));
export const render=(type)=>renderToString(React.createElement(DiscoverBrowse,{type})).replaceAll('<!-- -->','');
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /\/useDiscover$|\/DiscoverFilters$|contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const useSearch=()=>globalThis.address??{};export const useNavigate=()=>()=>{};export const useLocation=o=>o.select({state:globalThis.visit??{}});export const useParams=()=>({genreId:'35',...globalThis.params});export const Link=p=>React.createElement('a',{'aria-label':p['aria-label'],className:p.className,'data-to':p.to+(p.params?.genreId??''),'data-search':p.search?JSON.stringify(p.search):undefined,'data-state':p.state?JSON.stringify(p.state):undefined},p.children);"
      : /DiscoverFilters$/.test(s) ? "import React from 'react';export const DiscoverFilters=p=>React.createElement('i',{'data-filters':JSON.stringify([p.open,p.query])});"
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:false,hasPermission:()=>false});'
      : `const none=()=>undefined;export const useDiscoverDetails=()=>({});
export const useTopicKeyword=t=>t?globalThis.topic:undefined;export const useDiscoverBrowse=(type,query)=>({asked:(globalThis.browsed=query,globalThis.browses?.push([type,query])),titles:query.votes_min?globalThis.newTitles??[]:[],error:undefined,loading:false,loadingMore:false,hasMore:false,loadMore(){},retry(){}});
export const useMusicGenrePictures=none;export const useGenrePictures=()=>new Map([[16,'/genre.jpg']]);export const useDiscoverGenres=()=>globalThis.genres??{};export const useDiscoverGenre=()=>globalThis.genrePage;export const useDiscoverLanguages=none;export const useDiscoverRatings=none;export const useDiscoverCountries=none;export const useDiscoverFind=()=>({});
export const useDiscoverSearchPages=(q,type,filters)=>({titles:globalThis.ranking({}).titles,source:'tmdb',loading:false,loadingMore:false,hasMore:false,searchedPages:3,loadMore(){},retry(){},...globalThis.found,asked:globalThis.searched=[q,type,filters]});
export const useDiscoverStreamingServices=()=>globalThis.services;export const usePopularOnStreaming=(type,service)=>globalThis.ranking(service,type);`,
  }});
  const titles = [{media_type: 'movie', tmdb_id: 1, title: 'First', year: 2020, availability: []}, {media_type: 'movie', tmdb_id: 2, title: 'Second', year: 2021, availability: []}];
  globalThis.ranking = () => ({titles});
  globalThis.services = [{id: 337}, {id: 8}, {id: 2303}];

  await t.test('shows a tab for each service of the country, Netflix first', () => {
    assert.deepEqual(m.popularServicesIn([{id: 119}, {id: 531}, {id: 8}, {id: 4}]).map(s => s.name), ['Netflix', 'Prime Video', 'Paramount+']);
    const html = m.render('movie');
    assert.deepEqual([...html.matchAll(/role="tab"[^>]*aria-selected="(\w+)"[^>]*>([^<]+)</g)].map(x => [x[2], x[1]]), [['Netflix', 'true'], ['Disney+', 'false'], ['Paramount+', 'false']]);
    assert.match(html, /Popular on Netflix right now/);
    assert.match(html, /Number 1<.*First \(2020\).*Number 2<.*Second \(2021\)/s);
  });

  await t.test('keeps the row’s place while loading and says what went wrong', () => {
    globalThis.ranking = () => ({});
    assert.equal(m.render('movie').match(/<li /g).length, 10);
    globalThis.ranking = () => ({error: new Error('busy')});
    assert.match(m.render('movie'), /What’s popular on Netflix can’t be loaded right now\./);
    globalThis.ranking = () => ({titles: []});
    assert.match(m.render('movie'), /TMDB lists no movies on Netflix in your country\./);
    globalThis.ranking = () => ({titles});
  });

  await t.test('the page’s name is above the search box', () => {
    for (const [type, name] of [['movie', 'Movies'], ['tv', 'TV Shows']]) assert.match(m.render(type), new RegExp(`<h1[^>]*>${name}</h1>.*role="search"`, 's'));
  });

  await t.test('a search stays on the page and is for its kind only', () => {
    for (const [type, label] of [['movie', 'Search movies'], ['tv', 'Search TV shows']]) {
      globalThis.address = {q: 'up', genres: [18], sort: 'title-asc', providers: [8]};
      const html = m.render(type);
      assert.deepEqual(globalThis.searched, ['up', type, {genres: [18]}]);
      assert.match(html, new RegExp(`aria-label="${label}"[^>]*value="up"`));
      assert.match(html, /aria-label="Filters, 1 Active Filter"/, 'only the filters a search can use count');
      assert.doesNotMatch(html, /<button[^>]*disabled=""[^>]*title="Filters"|<button[^>]*title="Filters"[^>]*disabled=""/);
      assert.match(html, /First \(2020\)/);
      assert.doesNotMatch(html, /Popular on streaming|All movies|All TV shows/);
    }
    globalThis.address = {};
  });

  await t.test('says how far it looked when nothing matches', () => {
    globalThis.address = {q: 'up', genres: [27]};
    globalThis.found = {titles: [], hasMore: true, few: true};
    const html = m.render('movie');
    assert.match(html, /None of the 60 closest results for “up” match your filters\..*Clear filters.*Keep looking/s);
    globalThis.found = {titles: [], hasMore: false};
    assert.match(m.render('movie'), /Nothing found for “up” with your filters\./);
    assert.doesNotMatch(m.render('movie'), /Keep looking/);
    globalThis.found = {titles, hasMore: true, few: true};
    assert.match(m.render('movie'), /Look further/);
    globalThis.address = {q: 'up'};
    globalThis.found = {titles: []};
    assert.match(m.render('movie'), /Nothing found for “up”\.</);
    delete globalThis.found;
    globalThis.address = {};
  });

  await t.test('a description browses instead of searching for the words', () => {
    globalThis.searched = null;
    globalThis.address = {q: '80s horror', providers: [8], sort: 'rating-desc'};
    const html = m.render('movie');
    assert.match(html, /Understood as 1980s, Horror\..*Search for these exact words/s);
    assert.deepEqual([globalThis.searched, globalThis.browsed.genres, globalThis.browsed.from, globalThis.browsed.providers, globalThis.browsed.sort], [null, [27], '1980-01-01', [8], 'rating-desc']);
    globalThis.address = {q: '80s horror', exact: true};
    assert.doesNotMatch(m.render('movie'), /Understood as/);
    assert.equal(globalThis.searched[0], '80s horror');
    globalThis.address = {q: 'batman from the 80s', genres: [28]};
    assert.match(m.render('movie'), /Understood as “batman”, 1980s\./);
    assert.deepEqual(globalThis.searched, ['batman', 'movie', {from: '1980-01-01', to: '1989-12-31', genres: [28]}]);
    globalThis.address = {q: '80s movies about bats'};
    globalThis.topic = 5;
    m.render('movie');
    assert.deepEqual(globalThis.browsed.keywords, [5]);
    globalThis.topic = null;
    assert.doesNotMatch(m.render('movie'), /Understood as/, 'a topic TMDB has no keyword for is searched as typed');
    assert.equal(globalThis.searched[0], '80s movies about bats');
    globalThis.address = {};
  });

  await t.test('every example under the empty search box is understood as a description', () => {
    for (const type of ['movie', 'tv']) {
      const examples = m.SEARCH_EXAMPLES[type];
      assert.equal(examples.length, 3);
      for (const example of examples) assert.ok(m.describeTitles(example, type), example);
      const html = m.renderExamples(examples);
      assert.match(html, /Search for a title, or describe what you want:/);
      assert.deepEqual([...html.matchAll(/<button type="button"[^>]*>.*?<\/svg>([^<]+)<\/button>/g)].map(x => x[1]), [...examples]);
    }
    assert.doesNotMatch(m.render('movie'), /describe what you want/, 'nothing shows until the box is clicked');
  });

  await t.test('is on Movies and TV Shows, without filters, where there are services', () => {
    const shown = type => /Popular on streaming/.test(m.render(type));
    const asked = [];
    globalThis.ranking = (service, type) => { asked.push([type, service.id]); return {titles: []}; };
    assert.match(m.render('tv'), /Popular on streaming.*TMDB lists no TV shows on Netflix in your country\..*All TV shows/s);
    assert.match(m.render('movie'), /All movies/);
    assert.deepEqual(asked, [['tv', 'netflix'], ['movie', 'netflix']]);
    globalThis.ranking = () => ({titles});
    globalThis.address = {genres: [18]};
    assert.deepEqual([shown('movie'), shown('tv')], [false, false]);
    globalThis.address = {sort: 'title-asc'};
    assert.equal(shown('movie'), true);
    globalThis.services = undefined;
    assert.equal(shown('movie'), false);
  });

  await t.test('the best new releases are under the streaming row', () => {
    globalThis.newTitles = titles;
    globalThis.address = {};
    globalThis.services = [{id: 8}];
    for (const [type, votes, note] of [['movie', 300, 'Well rated and out in the last year'], ['tv', 100, 'Well rated and started in the last year']]) {
      globalThis.browses = [];
      const html = m.render(type);
      assert.match(html, new RegExp(`Popular on streaming.*Best new releases.*${note}.*First \\(2020\\).*All `, 's'));
      const query = globalThis.browses.find(b => b[1].votes_min)[1];
      assert.deepEqual({...query, from: undefined}, {from: undefined, release: 'out', score_min: 7, votes_min: votes});
      assert.ok(Math.abs(Date.now() - Date.parse(query.from) - 365 * 864e5) < 2 * 864e5, query.from);
      assert.ok(html.includes(`data-search="${JSON.stringify(query).replaceAll('"', '&quot;')}"`), 'See all lists the same titles');
    }
    globalThis.address = {genres: [18]};
    assert.doesNotMatch(m.render('movie'), /Best new releases/, 'not among filtered titles');
    globalThis.address = {};
    globalThis.newTitles = [];
    assert.doesNotMatch(m.render('movie'), /Best new releases/, 'not without titles');
  });

  await t.test('genres are above the streaming row and open their own pages', () => {
    globalThis.address = {};
    globalThis.services = [{id: 8}];
    globalThis.genres = {data: [{id: 16, name: 'Animation'}, {id: 35, name: 'Comedy'}]};
    for (const [type, list] of [['movie', 'movies'], ['tv', 'tv']]) {
      const html = m.render(type);
      assert.match(html, /Browse by genre.*Popular on streaming.*All /s);
      assert.deepEqual([...html.matchAll(/data-to="([^"]*genre[^"]*)"/g)].map(x => x[1]), [16, 210024, 35].map(id => `/discover/${list}/genre/$genreId${id}`), 'anime comes after animation');
      assert.match(html, /src="\/genre\.jpg"/);
    }
    globalThis.address = {genres: [16]};
    assert.doesNotMatch(m.render('movie'), /Browse by genre/);
    globalThis.address = {};
    globalThis.genres = {error: new Error('off')};
    assert.doesNotMatch(m.render('movie'), /Browse by genre/);
  });

  await t.test('the filters are open right away when that is what was chosen', () => {
    globalThis.address = {genres: [35]};
    assert.doesNotMatch(m.render('tv'), /data-filters/);
    globalThis.visit = {filtering: true};
    assert.match(m.render('tv'), /data-filters="\[true,\{&quot;genres&quot;:\[35\]\}\]"/);
    globalThis.visit = globalThis.address = {};
  });

  await t.test('a genre’s page shows its rows, each with its whole list', () => {
    const asked = [];
    globalThis.ranking = (service, type) => { asked.push(type); return {titles}; };
    globalThis.genrePage = {page: {genre: {id: 35, name: 'Comedy'}, rows: [{id: 'trending', title: 'Trending', browse: null, results: titles}, {id: 'dark-comedies', title: 'Dark comedies', browse: {genres: [35], keywords: [10123]}, results: titles}]}};
    const html = m.renderGenre('tv');
    assert.match(html, /<h1[^>]*>Comedy TV Shows<\/h1>.*Trending.*Popular on streaming.*Dark comedies.*All Comedy TV Shows/s);
    assert.match(html, /data-search="\{&quot;genres&quot;:\[35\]\}" data-state="\{&quot;filtering&quot;:true\}">Sort and filter</);
    assert.deepEqual([...html.matchAll(/aria-label="See all: ([^"]+)"/g)].map(x => x[1]), ['Dark comedies'], 'trending has no longer list');
    assert.deepEqual(asked, ['tv']);
    assert.match(html, /aria-label="Search Comedy TV Shows"/);

    const search = (address, type = 'tv') => { globalThis.searched = globalThis.browsed = undefined; globalThis.address = address; return m.renderGenre(type); };
    let found = search({q: 'up'});
    assert.deepEqual(globalThis.searched, ['up', 'tv', {genres: [35]}], 'a title is searched inside the genre');
    assert.doesNotMatch(found, /Trending|Dark comedies|All Comedy TV Shows/);
    globalThis.found = {titles: []};
    assert.match(search({q: 'zzz'}), /Nothing found for “zzz” in Comedy TV Shows\..*Search all TV shows/s);
    globalThis.found = {titles: [], hasMore: true};
    assert.match(search({q: 'zzz'}), /None of the 60 closest results for “zzz” are Comedy TV Shows\..*Keep looking/s);
    globalThis.found = undefined;
    found = search({q: 'shows from the 2000s'});
    assert.deepEqual([globalThis.searched, globalThis.browsed.genres, globalThis.browsed.from, globalThis.browsed.to], [undefined, [35], '2000-01-01', '2009-12-31'], 'a description lists the genre');
    assert.match(found, /Understood as.*2000s/s);
    assert.doesNotMatch(found, /Trending/);
    search({q: 'shows with no comedy'});
    assert.equal(globalThis.searched?.[0], 'shows with no comedy', 'a description never leaves the genre');
    globalThis.genrePage = {page: {genre: {id: 210024, name: 'Anime'}, rows: []}};
    search({q: 'up'});
    assert.deepEqual(globalThis.searched, ['up', 'tv', {anime: 'only'}]);
    search({q: 'shows rated 8+ no anime'});
    assert.deepEqual(globalThis.searched?.[2], {anime: 'only'});
    for (const [type, examples] of Object.entries(m.GENRE_SEARCH_EXAMPLES)) for (const e of examples) assert.ok(m.describeTitles(e, type) && !m.describeTitles(e, type).name, e);
    globalThis.address = {};

    globalThis.genrePage = {error: new Error('TMDB can’t be reached right now')};
    assert.match(m.renderGenre('movie'), /This genre can’t be shown.*TMDB can’t be reached right now.*Try again.*All movies/s);
    globalThis.genrePage = {};
    globalThis.params = {genreId: 'x'};
    assert.match(m.renderGenre('movie'), /There is no such genre\./);
  });
});
