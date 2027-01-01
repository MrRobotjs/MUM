import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('the search box above a title’s page', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.place; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverPoster} from './src/components/discover/DiscoverPosters';import {DiscoverSearchBar} from './src/components/discover/DiscoverSearch';
export {searchPlace} from './src/lib/discover';
const title={media_type:'movie',tmdb_id:7,title:'Seven',year:1995,availability:[],poster_url:null};
export const poster=()=>renderToString(React.createElement(DiscoverPoster,{title}));
export const bar=()=>renderToString(React.createElement(DiscoverSearchBar));
`, {mock: {
    filter: s => s === '@tanstack/react-router' || /contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const useNavigate=()=>()=>{};export const useLocation=o=>o.select({state:{},...globalThis.place});export const Link=p=>React.createElement('a',{'data-state':p.state?JSON.stringify(p.state):undefined},p.children);"
      : 'export const useAuth=()=>({hasPermission:()=>false});',
  }});

  await t.test('belongs to the page the visit started on', () => {
    for (const path of ['/discover/movies', '/discover/movies/genre/28']) assert.equal(m.searchPlace(path, undefined), 'movie');
    for (const path of ['/discover/tv', '/discover/tv/genre/18']) assert.equal(m.searchPlace(path, 'movie'), 'tv');
    for (const path of ['/discover', '/discover/movie/7', '/discover/tv/7', '/discover/tv/7/cast', '/home']) assert.equal(m.searchPlace(path, undefined), undefined, path);
    for (const path of ['/discover/movie/7', '/discover/tv/7', '/discover/person/3']) assert.equal(m.searchPlace(path, 'movie'), 'movie', path);
    assert.equal(m.searchPlace('/discover', 'movie'), undefined, 'Discover searches everything');
    assert.equal(m.searchPlace('/discover/movie/7', 'other'), undefined);
  });

  await t.test('is passed on by every poster', () => {
    const passed = place => { globalThis.place = place; return /data-state="([^"]*)"/.exec(m.poster())?.[1]; };
    assert.equal(passed({pathname: '/discover/movies'}), '{&quot;searchIn&quot;:&quot;movie&quot;}');
    assert.equal(passed({pathname: '/discover/person/3', state: {searchIn: 'tv'}}), '{&quot;searchIn&quot;:&quot;tv&quot;}');
    assert.equal(passed({pathname: '/discover'}), undefined);
  });

  await t.test('says where it searches', () => {
    for (const [searchIn, label] of [['movie', 'Search movies'], ['tv', 'Search TV shows'], [undefined, 'Search Discover']]) {
      globalThis.place = {pathname: '/discover/movie/7', state: {searchIn}};
      assert.match(m.bar(), new RegExp(`aria-label="${label}"`));
    }
  });
});
