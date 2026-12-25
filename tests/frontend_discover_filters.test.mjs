import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The filter panel: several original languages as chips, content ratings as toggles,
// and streaming services for a chosen country with the rest behind Show More.
test('Discover filter panel', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.servicesRegion; });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {DiscoverFilters} from './src/components/discover/DiscoverFilters';
export const render=(query,type='movie')=>renderToString(React.createElement(DiscoverFilters,{type,query,open:true,onOpenChange(){},onChange(){}}));
`, {mock: {
    filter: s => /hooks\/useDiscover$|components\/ui\/sheet$/.test(s),
    module: s => /sheet$/.test(s)
      ? "import React from 'react';const Box=(p)=>React.createElement('div',null,p.children);export const Sheet=Box,SheetContent=Box,SheetHeader=Box,SheetTitle=Box,SheetDescription=Box,SheetClose=Box;"
      : `export const useDiscoverGenres=()=>[];export const useDiscoverFind=()=>({found:undefined,searching:false});
export const useDiscoverLanguages=()=>[{code:'en',name:'English'},{code:'es',name:'Spanish'},{code:'fr',name:'French'}];
export const useDiscoverRatings=()=>[{code:'NR',order:0},{code:'G',order:1},{code:'PG',order:2}];
export const useDiscoverCountries=()=>[{code:'CA',name:'Canada'},{code:'US',name:'United States of America'}];
export const useDiscoverStreamingServices=(type,region)=>{globalThis.servicesRegion=region;return Array.from({length:30},(_,i)=>({id:i+1,name:'Service '+(i+1),logo_url:null}))};`,
  }});

  await t.test('picked languages show as chips that can be removed', () => {
    const html = m.render({language: ['en', 'es']});
    assert.match(html, /aria-label="Remove English"/);
    assert.match(html, /aria-label="Remove Spanish"/);
    assert.doesNotMatch(html, /Remove French/);
    assert.match(html, /aria-label="Clear languages"/);
  });

  await t.test('content ratings are toggles', () => {
    const html = m.render({rating: ['PG']});
    assert.match(html, /aria-pressed="true"[^>]*>PG</);
    assert.match(html, /aria-pressed="false"[^>]*>G</);
    assert.match(html, /aria-pressed="false"[^>]*>NR</);
  });

  await t.test('streaming services are for the picked country, the rest behind Show More', () => {
    const html = m.render({watch_region: 'CA'});
    assert.equal(globalThis.servicesRegion, 'CA');
    assert.match(html, /aria-label="Service 24"/);
    assert.doesNotMatch(html, /aria-label="Service 25"/);
    assert.match(html, />Show More</);
    assert.match(html, /aria-label="Streaming country"/);
  });
});
