import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The library picker shared by invites and editing users.
async function load() {
  return loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {LibraryAccessPicker} from './src/components/common/LibraryAccessPicker';
export const render=props=>renderToString(React.createElement(LibraryAccessPicker,{onToggle(){},onAll(){},onNone(){},...props})).replaceAll('<!-- -->','');
`);
}

const libraries = [{id: '1', name: 'Movies'}, {id: '2', name: 'TV Shows'}];

test('the library picker counts, lists and marks libraries', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const m = await load();

  const html = m.render({libraries, isSelected: id => id === '1', changed: id => id === '2'});
  assert.match(html, />Library Access</);
  assert.match(html, /Search libraries/);
  assert.match(html, />1\/2 selected</);
  const compact = m.render({libraries, isSelected: id => id === '1', compact: true});
  assert.doesNotMatch(compact, /Library Access/, 'compact: no heading');
  assert.doesNotMatch(compact, /Search libraries/, 'compact: no search box');
  assert.match(compact, />All<\/button>[^]*?>None<\/button>[^]*?>1\/2 selected</, 'compact: the count follows All and None');
  assert.match(html, /title="Movies"/);
  assert.match(html, /title="TV Shows"/);
  assert.equal((html.match(/aria-label="Changed"/g) ?? []).length, 1, 'only the changed library is marked');
  assert.match(html, /title="TV Shows"[^]*?aria-label="Changed"/);

  const loading = m.render({libraries, isSelected: () => false, status: 'Loading libraries...'});
  assert.match(loading, /Loading libraries\.\.\./);
  assert.doesNotMatch(loading, /title="Movies"/, 'a status replaces the list');
  assert.match(loading, />0\/2 selected</);

  assert.match(m.render({libraries: [], isSelected: () => false}), /No libraries found/);
  assert.match(m.render({libraries, isSelected: () => false, label: 'Selected libraries only'}), />Selected libraries only</);
});
