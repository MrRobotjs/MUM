import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('sideways-scrolling rows', async t => {
  const m = await loadFrontend("export * from './src/lib/scrollEdges';");

  await t.test('names the sides with more past them', () => {
    const edges = (scrollLeft, clientWidth, scrollWidth) => m.scrollEdges({scrollLeft, clientWidth, scrollWidth});
    assert.equal(edges(0, 300, 300), 'none');
    assert.equal(edges(0.6, 300, 301), 'none');
    assert.equal(edges(0, 300, 500), 'end');
    assert.equal(edges(100, 300, 500), 'both');
    assert.equal(edges(199.5, 300, 500), 'start');
  });

  await t.test('centres an item without passing either end', () => {
    const row = {clientWidth: 300, scrollWidth: 500};
    assert.equal(m.centredScroll(row, {offset: 0, width: 80}), 0);
    assert.equal(m.centredScroll(row, {offset: 200, width: 100}), 100);
    assert.equal(m.centredScroll(row, {offset: 420, width: 80}), 200);
    assert.equal(m.centredScroll({clientWidth: 300, scrollWidth: 300}, {offset: 200, width: 100}), null);
  });
});
