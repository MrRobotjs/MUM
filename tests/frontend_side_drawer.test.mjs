import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Every side drawer has the same frame: a raised header with an icon, a body
// that alone scrolls, and on a phone a strip of the page left to tap.
test('side drawers', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {faGear} from '@fortawesome/free-solid-svg-icons';import {FilterDrawer,SideDrawer} from './src/components/ui/side-drawer';
const h=React.createElement;
import {Input} from './src/components/ui/input';
export const input=(type)=>renderToString(h(Input,{type}));
export const drawer=(props)=>renderToString(h(SideDrawer,{open:true,onOpenChange(){},icon:faGear,title:'Manage movie',...props},'Body'));
export const filters=(active)=>renderToString(h(FilterDrawer,{open:true,onOpenChange(){},active,onClear(){}},'Body'));
`, {mock: {
    filter: s => /components\/ui\/sheet$/.test(s),
    module: () => `import React from 'react';const box=(slot)=>({children,className})=>React.createElement('div',{'data-slot':slot,className},children);
export const Sheet=box('sheet'),SheetContent=box('content'),SheetHeader=box('header'),SheetTitle=box('title'),SheetDescription=box('description'),SheetClose=({children})=>children;`,
  }});

  await t.test('leaves a 48px strip on a phone and scrolls only its body', () => {
    const html = m.drawer();
    assert.match(html, /data-slot="content" class="[^"]*w-\[calc\(100%-3rem\)\][^"]*sm:max-w-md/);
    assert.match(html, /<div class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto[^"]*">Body<\/div>/);
    assert.match(html, /aria-label="Close"/);
  });

  await t.test('date and time boxes keep to their width on every phone', () => {
    for (const type of ['date', 'datetime-local', 'time']) assert.match(m.input(type), /appearance-none/);
    assert.doesNotMatch(m.input('text'), /appearance-none/);
  });

  await t.test('shows a description and a bottom bar only when given', () => {
    assert.doesNotMatch(m.drawer(), /data-slot="description"|data-drawer-actions/);
    const html = m.drawer({description: 'Ray Gunn', actions: 'Save'});
    assert.match(html, /data-slot="description"[^>]*>Ray Gunn</);
    assert.match(html, /data-drawer-actions[^>]*>Save</);
  });

  await t.test('filters count what is on and clear it from the bottom bar', () => {
    const on = m.filters(3);
    assert.match(on, /data-slot="badge"[^>]*>3</);
    assert.match(on, /class="sr-only">3 Active Filters</);
    assert.doesNotMatch(on, /disabled=""[^>]*>Clear All/);
    const off = m.filters(0);
    assert.doesNotMatch(off, /data-slot="badge"/);
    assert.match(off, /disabled=""[^>]*>Clear All/);
    assert.match(off, />Done</);
  });
});

test('no screen builds a side drawer of its own', () => {
  const root = new URL('../frontend/src/', import.meta.url);
  for (const path of readdirSync(root, {recursive: true}).map(p => p.replaceAll('\\', '/'))) {
    if (!path.endsWith('.tsx') || path.startsWith('components/ui/')) continue;
    assert.doesNotMatch(readFileSync(new URL(path, root), 'utf8'), /<SheetContent\b/, `${path} uses the shared drawer`);
  }
});
