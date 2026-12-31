import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('Popular on streaming', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } for (const k of ['services', 'ranking', 'address', 'searched', 'browsed', 'topic', 'found']) delete globalThis[k]; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverBrowse} from './src/components/discover/DiscoverBrowse';
export * from './src/lib/streamingServices';
export const render=(type)=>renderToString(React.createElement(DiscoverBrowse,{type})).replaceAll('<!-- -->','');
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /hooks\/useDiscover$|discover\/DiscoverSearch$|contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const useSearch=()=>globalThis.address??{};export const useNavigate=()=>()=>{};export const Link=p=>React.createElement('a',{'aria-label':p['aria-label']},p.children);"
      : /DiscoverSearch$/.test(s) ? 'export const DiscoverSearchBar=()=>null;'
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({isAdministrator:false,hasPermission:()=>false});'
      : `const none=()=>undefined;export const useDiscoverDetails=()=>({});
export const useTopicKeyword=t=>t?globalThis.topic:undefined;export const useDiscoverBrowse=(type,query)=>({asked:globalThis.browsed=query,titles:[],error:undefined,loading:false,loadingMore:false,hasMore:false,loadMore(){},retry(){}});
export const useGenrePictures=none;export const useDiscoverGenres=none;export const useDiscoverLanguages=none;export const useDiscoverRatings=none;export const useDiscoverCountries=none;export const useDiscoverFind=()=>({});
export const useDiscoverSearchPages=(q,type,filters)=>({titles:globalThis.ranking({}).titles,source:'tmdb',loading:false,loadingMore:false,hasMore:false,searchedPages:3,loadMore(){},retry(){},...globalThis.found,asked:globalThis.searched=[q,type,filters]});
export const useDiscoverStreamingServices=()=>globalThis.services;export const usePopularOnStreaming=(service)=>globalThis.ranking(service);`,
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
      assert.doesNotMatch(html, /Popular on streaming|All movies/);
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

  await t.test('is only on Movies, without filters, where there are services', () => {
    const shown = type => /Popular on streaming/.test(m.render(type));
    assert.equal(shown('tv'), false);
    globalThis.address = {genres: [18]};
    assert.equal(shown('movie'), false);
    globalThis.address = {sort: 'title-asc'};
    assert.equal(shown('movie'), true);
    globalThis.services = undefined;
    assert.equal(shown('movie'), false);
  });
});
