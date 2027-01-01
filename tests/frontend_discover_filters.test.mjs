import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The sort and filters, one tab at a time, each marked with what is picked in it.
test('Discover filters', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.servicesRegion; delete globalThis.ownCountry; delete globalThis.dialog; delete globalThis.filterTab; delete globalThis.applied; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverFilters} from './src/components/discover/DiscoverFilters';import {MusicFilters} from './src/components/discover/MusicFilters';
const props=(tab,query)=>{globalThis.filterTab=tab;return {query,open:true,onOpenChange(){},onApply(next){globalThis.applied=next}}};
export const render=(tab,query,type='movie')=>renderToString(React.createElement(DiscoverFilters,{type,...props(tab,query)})).replaceAll('<!-- -->','');
export const music=(tab,query)=>renderToString(React.createElement(MusicFilters,props(tab,query))).replaceAll('<!-- -->','');
export * from './src/components/discover/FiltersDialog';
export const dialog=(p)=>renderToString(React.createElement(FiltersDialog,{open:true,onOpenChange(){},onClear(){},onApply(){},active:0,...p})).replaceAll('<!-- -->','');
import {FiltersDialog} from './src/components/discover/FiltersDialog';import {faFilter} from '@fortawesome/free-solid-svg-icons';
export const tab=(over)=>({id:'one',label:'One',icon:faFilter,on:false,content:'Body one',...over});
`, {mock: {
    filter: s => /hooks\/useDiscover$|hooks\/useAccountDisplay$|components\/ui\/responsive-dialog$|\/FiltersDialog$/.test(s) && !s.startsWith('./src/'),
    module: s => /responsive-dialog$/.test(s)
      ? "import React from 'react';export const ResponsiveDialog=(p)=>React.createElement('div',null,p.title,p.description,p.children,p.footer);"
      : /useAccountDisplay$/.test(s) ? "export const useAccountDisplay=()=>({country:globalThis.ownCountry??'US'});"
      : /FiltersDialog$/.test(s)
      ? "import React from 'react';export const FiltersDialog=(p)=>{globalThis.dialog=p;const t=p.tabs.find(t=>t.id===globalThis.filterTab);return React.createElement('div',null,t.content)};export const SortChoices=(p)=>React.createElement('div',{'data-sort':p.value},p.sorts.length);"
      : `export const useDiscoverGenres=()=>({data:[{id:28,name:'Action'},{id:12,name:'Adventure'},{id:37,name:'Western'}]});export const useGenrePictures=()=>new Map([[28,'/api/discover/images?p=a']]);
export const useMusicGenres=()=>({genres:[],loading:false});export const useMusicGenrePictures=()=>undefined;export const useDiscoverFind=()=>({found:undefined,searching:false});
export const useDiscoverLanguages=()=>[{code:'en',name:'English'},{code:'es',name:'Spanish'},{code:'fr',name:'French'}];
export const useDiscoverRatings=()=>[{code:'NR',order:0},{code:'G',order:1},{code:'PG',order:2}];
export const useDiscoverCountries=()=>[{code:'CA',name:'Canada'},{code:'US',name:'United States of America'}];
export const useDiscoverStreamingServices=(type,region)=>{globalThis.servicesRegion=region;return Array.from({length:30},(_,i)=>({id:i+1,name:'Service '+(i+1),logo_url:null}))};`,
  }});

  await t.test('picked languages show as chips that can be removed', () => {
    const html = m.render('details', {language: ['en', 'es']});
    assert.match(html, /aria-label="Remove English"/);
    assert.match(html, /aria-label="Remove Spanish"/);
    assert.doesNotMatch(html, /Remove French/);
    assert.match(html, /aria-label="Clear languages"/);
  });

  await t.test('content ratings are toggles', () => {
    const html = m.render('ratings', {rating: ['PG']});
    assert.match(html, /aria-pressed="true"[^>]*>PG</);
    assert.match(html, /aria-pressed="false"[^>]*>G</);
    assert.match(html, /aria-pressed="false"[^>]*>NR</);
  });

  await t.test('streaming services are for the account’s own country until another is picked', () => {
    globalThis.ownCountry = 'CA';
    m.render('streaming', {});
    assert.equal(globalThis.servicesRegion, 'CA');
    m.render('streaming', {watch_region: 'US'});
    assert.equal(globalThis.servicesRegion, 'US');
    delete globalThis.ownCountry;
  });

  await t.test('streaming services are for the picked country, the rest behind Show More', () => {
    const html = m.render('streaming', {watch_region: 'CA'});
    assert.equal(globalThis.servicesRegion, 'CA');
    assert.match(html, /aria-label="Service 24"/);
    assert.doesNotMatch(html, /aria-label="Service 25"/);
    assert.match(html, />Show More</);
    assert.match(html, /aria-label="Streaming country"/);
  });

  const marks = () => Object.fromEntries(globalThis.dialog.tabs.map(t => [t.id, `${t.on ? '•' : ''}${t.summary ?? ''}`]));

  await t.test('each tab says what is picked in it and is marked once it is', () => {
    m.render('sort', {});
    assert.deepEqual(marks(), {sort: 'Popularity Descending', genres: '', release: '', ratings: '', details: '', keywords: '', streaming: ''});
    assert.equal(globalThis.dialog.active, 0);
    m.render('sort', {sort: 'rating-desc', genres: [28, 12], exclude_genres: [37], from: '2010-01-01', to: '2019-12-31', release: 'out', rating: ['PG'], score_min: 6, runtime_max: 120, language: ['en'], studio: 420, keywords: [1], exclude_keywords: [2], providers: [8]});
    assert.deepEqual(marks(), {sort: '•TMDB Rating Descending', genres: '•2 shown, 1 hidden', release: '•Out now, 2010–2019', ratings: '•PG, Score 6+', details: '•Up to 120 min, English, 1 studio', keywords: '•2 keywords', streaming: '•1 service'});
    m.render('sort', {status: [0, 3]}, 'tv');
    assert.equal(marks().release, '•2 show statuses');
    m.music('genres', {types: ['ep'], exclude_genres: ['pop']});
    assert.deepEqual(marks(), {sort: 'Popular This Week', type: '•EP', genres: '•1 hidden', release: ''});
    assert.match(m.music('release', {years: '1990-1999'}), /aria-pressed="true"[^>]*>1990s</);
    assert.equal(marks().release, '•1990–1999');
    m.music('release', {years: '2026-'});
    assert.equal(marks().release, '•From 2026');
    m.music('genres', {q: 'blonde'});
    assert.deepEqual(Object.keys(marks()), ['type', 'genres', 'release'], 'a search has no sort');
  });

  await t.test('genres are picture cards that say whether they are shown or hidden', () => {
    const html = m.render('genres', {genres: [28], exclude_genres: [37]});
    assert.match(html, /aria-label="Action, shown"[^>]*><img src="\/api\/discover\/images\?p=a" alt=""/);
    assert.match(html, /aria-label="Adventure"/);
    assert.match(html, /aria-label="Western, hidden"/);
    assert.match(html, /Pick a genre once to show it, twice to hide it\./);
  });

  await t.test('Release has a status, decades and exact dates', () => {
    const html = m.render('release', {release: 'upcoming'});
    assert.match(html, /aria-pressed="true"[^>]*>Upcoming</);
    assert.match(html, /aria-pressed="false"[^>]*>Any</);
    assert.match(html, />1950s<.*>Older</s);
    assert.doesNotMatch(html, /Show Status/);
    const tv = m.render('release', {from: '1990-01-01', to: '1999-12-31'}, 'tv');
    assert.match(tv, /aria-pressed="true"[^>]*>1990s</);
    assert.match(tv, /type="date"[^>]*value="1990-01-01"/);
    assert.match(tv, />First Air Date<.*>Show Status</s);
  });

  await t.test('Show Results hands over the picks, with dates picked back to front turned around', () => {
    m.render('sort', {from: '2020-05-01', to: '2010-01-01', genres: [28]});
    globalThis.dialog.onApply();
    assert.deepEqual([globalThis.applied.from, globalThis.applied.to, globalThis.applied.genres], ['2010-01-01', '2020-05-01', [28]]);
  });

  await t.test('the dialog lists its tabs, marks changed ones and can only clear what is on', () => {
    const tabs = [m.tab({}), m.tab({id: 'genres', label: 'Two', summary: '2 shown', on: true, content: 'Body two'})];
    const html = m.dialog({tabs, active: 2});
    assert.match(html, /aria-current="true"[^>]*>.*Two.*2 shown.*>changed</s);
    assert.match(html, /<nav[^>]*class="[^"]*overflow-x-auto[^"]*data-\[more=end\]:mask-r-from/, 'the row fades where more tabs follow');
    assert.match(html, /Body two/);
    assert.doesNotMatch(html, /Body one/);
    assert.equal(html.match(/>changed</g).length, 1);
    assert.match(html, /2 Active Filters/);
    assert.match(html, />Show Results</);
    assert.doesNotMatch(html, /disabled=""[^>]*>Clear All/);
    assert.match(m.dialog({tabs}), /disabled=""[^>]*>Clear All/);
  });
});
