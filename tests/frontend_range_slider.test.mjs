import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The two-thumb range slider: values snap to the step, thumbs never cross,
// and each thumb is a labelled slider for keyboards and screen readers.
test('range slider', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';import {RangeSlider} from './src/components/ui/slider';
export {snapToStep,valueAtPosition,nearestThumb,moveThumb,keyedValue} from './src/components/ui/slider';
export const render=(props)=>renderToString(React.createElement(RangeSlider,props));
`);

  await t.test('values snap to the step inside the bounds', () => {
    assert.equal(m.snapToStep(12.4, 0, 400, 5), 10);
    assert.equal(m.snapToStep(12.6, 0, 400, 5), 15);
    assert.equal(m.snapToStep(-3, 0, 400, 5), 0);
    assert.equal(m.snapToStep(999, 0, 400, 5), 400);
    assert.equal(m.snapToStep(7.3, 1, 10, 0.5), 7.5);
    assert.equal(m.snapToStep(0.1 + 0.2, 0, 1, 0.1), 0.3);
  });

  await t.test('a pointer position becomes a value along the track', () => {
    const track = {left: 100, width: 216};
    // The thumbs' centres stay 8px inside each end.
    assert.equal(m.valueAtPosition(108, track, 0, 400, 5), 0);
    assert.equal(m.valueAtPosition(308, track, 0, 400, 5), 400);
    assert.equal(m.valueAtPosition(208, track, 0, 400, 5), 200);
    assert.equal(m.valueAtPosition(0, track, 0, 400, 5), 0);
    assert.equal(m.valueAtPosition(999, track, 0, 400, 5), 400);
  });

  await t.test('the nearer thumb is taken; on a tie the upper one, unless both are at the top', () => {
    assert.equal(m.nearestThumb(10, [0, 100], 400), 0);
    assert.equal(m.nearestThumb(90, [0, 100], 400), 1);
    assert.equal(m.nearestThumb(40, [50, 50], 400), 0);
    assert.equal(m.nearestThumb(60, [50, 50], 400), 1);
    assert.equal(m.nearestThumb(50, [50, 50], 400), 1);
    assert.equal(m.nearestThumb(400, [400, 400], 400), 0);
  });

  await t.test('thumbs never cross', () => {
    assert.deepEqual(m.moveThumb([20, 60], 0, 80), [60, 60]);
    assert.deepEqual(m.moveThumb([20, 60], 1, 10), [20, 20]);
    assert.deepEqual(m.moveThumb([20, 60], 0, 30), [30, 60]);
  });

  await t.test('keys move by a step, ten steps, or to an end', () => {
    const at = (key, value) => m.keyedValue(key, value, 0, 400, 5);
    assert.equal(at('ArrowRight', 100), 105);
    assert.equal(at('ArrowUp', 100), 105);
    assert.equal(at('ArrowLeft', 100), 95);
    assert.equal(at('ArrowDown', 0), 0);
    assert.equal(at('PageUp', 100), 150);
    assert.equal(at('PageDown', 30), 0);
    assert.equal(at('Home', 100), 0);
    assert.equal(at('End', 100), 400);
    assert.equal(at('Tab', 100), null);
  });

  await t.test('each thumb is a labelled slider', () => {
    const html = m.render({min: 0, max: 400, step: 5, value: [30, 400], labels: ['Shortest runtime', 'Longest runtime'],
      valueText: v => v === 400 ? 'No limit' : `${v} minutes`, onValueChange() {}, onValueCommit() {}});
    const thumbs = html.match(/<[^>]*role="slider"[^>]*>/g);
    assert.equal(thumbs.length, 2);
    assert.match(thumbs[0], /aria-label="Shortest runtime"/);
    assert.match(thumbs[0], /aria-valuenow="30"/);
    assert.match(thumbs[0], /aria-valuetext="30 minutes"/);
    assert.match(thumbs[0], /aria-valuemin="0"/);
    assert.match(thumbs[1], /aria-label="Longest runtime"/);
    assert.match(thumbs[1], /aria-valuetext="No limit"/);
    assert.match(thumbs[1], /aria-valuemax="400"/);
    assert.match(thumbs[1], /tabindex="0"/);
  });
});
