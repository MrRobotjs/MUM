import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// A Discover grid keeps the posters it has when a later page fails, and offers to try that page again.
test('Discover paged grid', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverPagedGrid} from './src/components/discover/DiscoverPagedGrid';
export const render=(props)=>renderToString(React.createElement(DiscoverPagedGrid,{loading:false,loadingMore:false,hasMore:true,loadMore(){},retry(){},empty:'Nothing here.',...props}));
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{'aria-label':p['aria-label']},p.children);export const useLocation=o=>o.select({pathname:'/discover',state:{}});"
      : 'export const useAuth=()=>({isAdministrator:false,hasPermission:()=>false});',
  }});
  const titles = [{media_type: 'movie', tmdb_id: 1, title: 'First', year: 2020, availability: []}, {media_type: 'tv', tmdb_id: 2, title: 'Second', year: 2021, availability: []}];

  await t.test('a failed later page keeps the posters and offers Try again', () => {
    const html = m.render({titles, error: new Error('TMDB is busy')});
    assert.match(html, /aria-label="First \(2020\)"/);
    assert.match(html, /aria-label="Second \(2021\)"/);
    assert.match(html, /TMDB is busy/);
    assert.match(html, />Try again</);
    assert.doesNotMatch(html, />Load more</);
  });

  await t.test('a title TMDB has no poster for says so', () => {
    const html = m.render({titles: [{...titles[0], poster_url: null}], hasMore: false});
    assert.match(html, />No poster</);
  });

  await t.test('without an error the next page is offered', () => {
    const html = m.render({titles});
    assert.match(html, />Load more</);
    assert.doesNotMatch(html, /Try again/);
  });
});

// The filter panel's choices are asked for only once the panel is opened.
test('Discover browse page', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.lookups; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverBrowse} from './src/components/discover/DiscoverBrowse';
export const render=(type)=>renderToString(React.createElement(DiscoverBrowse,{type}));
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /hooks\/useDiscover$|discover\/DiscoverSearch$/.test(s),
    module: s => s === '@tanstack/react-router' ? 'export const useSearch=()=>({genres:[18]});export const useNavigate=()=>()=>{};export const useLocation=o=>o.select({state:{}});export const Link=()=>null;'
      : /DiscoverSearch$/.test(s) ? 'export const DiscoverSearchBar=()=>null;'
      : `const ask=(name)=>(...args)=>{(globalThis.lookups??=[]).push(name);return undefined};
export const useDiscoverDetails=()=>({});
export const useDiscoverSearchPages=()=>({});export const useDiscoverBrowse=()=>({titles:[],error:undefined,loading:false,loadingMore:false,hasMore:false,loadMore(){},retry(){}});
export const useTopicKeyword=()=>undefined;export const usePopularOnStreaming=()=>({});export const useMusicGenrePictures=()=>undefined;export const useGenrePictures=()=>undefined;export const useDiscoverGenres=ask('genres');export const useDiscoverLanguages=ask('languages');export const useDiscoverRatings=ask('ratings');
export const useDiscoverStreamingServices=ask('services');export const useDiscoverCountries=ask('countries');export const useDiscoverFind=(...a)=>{ask('find')(...a);return {found:undefined,searching:false}};`,
  }});

  await t.test('a closed panel asks TMDB for nothing', () => {
    const html = m.render('movie');
    assert.match(html, /aria-label="Filters, 1 Active Filter"/);
    assert.deepEqual(globalThis.lookups ?? [], []);
  });
});
