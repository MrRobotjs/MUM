import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';

const wide = '/api/media/backdrops/7?s=a', poster = '/api/media/images/7?s=a';

test("a header shows its wide pictures, or its poster blurred when there are none", async t => {
  // React keeps MessageChannels open after rendering; close them so the run ends.
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const {render} = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {HeaderBackdrop} from './src/components/common/HeaderBackdrop';
export const render=props=>renderToString(React.createElement(HeaderBackdrop,props));
`);
  const pictures = props => render(props).match(/<img[^>]*>/g) ?? [];
  const [only, ...rest] = pictures({wide: [wide], poster});
  assert.equal(rest.length, 0, 'the poster stays away while there is a wide picture');
  assert.ok(only.includes(wide) && only.includes('opacity-40') && !only.includes('blur'));
  for (const none of [[], [null], [undefined]]) {
    const [fallback, ...more] = pictures({wide: none, poster});
    assert.equal(more.length, 0);
    assert.ok(fallback.includes(poster) && fallback.includes('blur-2xl') && fallback.includes('opacity-40'));
  }
  assert.equal(pictures({wide: [null], poster: null}).length, 0);
  assert.equal(pictures({wide: [null], poster: ''}).length, 0, 'library titles without a poster have an empty address');
  const several = pictures({wide: [wide, '/api/discover/images?ref=b'], poster});
  assert.deepEqual(several.map(img => /opacity-(\d+)/.exec(img)[1]), ['40', '0'], 'one at a time');
});

test('every title header uses the shared background', () => {
  for (const page of ['DiscoverTitlePage', 'DiscoverCollectionPage', 'DiscoverPersonPage', 'DiscoverAlbumPage', 'MediaDetailPage']) {
    assert.match(readFileSync(new URL(`../frontend/src/pages/${page}.tsx`, import.meta.url), 'utf8'), /<HeaderBackdrop /, page);
  }
});
