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

  await t.test('a button never aims past either end', () => {
    const step = (scrollLeft, direction, scrollWidth = 1000) => m.steppedScroll({scrollLeft, clientWidth: 300, scrollWidth}, direction);
    assert.deepEqual([step(500, -1), step(100, -1), step(0, -1), step(-80, -1)], [260, 0, 0, 0]);
    assert.deepEqual([step(100, 1), step(600, 1), step(700, 1), step(0, 1, 200)], [340, 700, 700, 0]);
  });

  await t.test('centres an item without passing either end', () => {
    const row = {clientWidth: 300, scrollWidth: 500};
    assert.equal(m.centredScroll(row, {offset: 0, width: 80}), 0);
    assert.equal(m.centredScroll(row, {offset: 200, width: 100}), 100);
    assert.equal(m.centredScroll(row, {offset: 420, width: 80}), 200);
    assert.equal(m.centredScroll({clientWidth: 300, scrollWidth: 300}, {offset: 200, width: 100}), null);
  });
});
