import assert from 'node:assert/strict';
import test from 'node:test';
import {readdirSync, readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const root = new URL('../frontend/src/', import.meta.url);

test('the search box shows a magnifying glass, and a clear button in its place while there is text', async t => {
  // React keeps MessageChannels open after rendering; close them so the run ends.
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const {render} = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {SearchInput} from './src/components/common/SearchInput';
export const render=props=>renderToString(React.createElement(SearchInput,{onChange(){},'aria-label':'Search things',...props}));
`);
  const empty = render({value: ''}), typed = render({value: 'lamp'});
  assert.match(empty, /data-icon="magnifying-glass"/);
  assert.doesNotMatch(empty, /<button/);
  assert.match(typed, /<button[^>]*aria-label="Clear search"/);
  assert.doesNotMatch(typed, /data-icon="magnifying-glass"/);
  assert.match(typed, /<button[^>]*type="button"/, 'clearing never sends the form around it');
  assert.doesNotMatch(render({value: 'lamp', disabled: true}), /<button/);
  assert.match(empty, /<div class="[^"]*\bh-9\b/);
  assert.match(render({value: '', size: 'lg'}), /<div class="[^"]*\bh-11\b/);
});

test('every search in the app uses the shared box', () => {
  for (const file of readdirSync(root, {recursive: true}).map(String).filter(name => name.endsWith('.tsx') && !name.endsWith('SearchInput.tsx'))) {
    const text = readFileSync(new URL(file.replaceAll('\\', '/'), root), 'utf8');
    assert.doesNotMatch(text, /<(?:Input|input)\b(?:=>|[^>])*(?:type="search"|placeholder=(?:"|\{`)(?:Search|Find) )/, file);
  }
});

test('Issues searches once typing pauses', () => {
  const page = readFileSync(new URL('pages/IssuesPage.tsx', root), 'utf8');
  assert.match(page, /window\.setTimeout\(\(\) => searchLater\(draft\), 400\)/);
});
