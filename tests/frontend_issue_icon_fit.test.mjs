import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';

test('timeline icon artwork fits the same circular space', async t => {
  const document = globalThis.document, Path2D = globalThis.Path2D;
  t.after(() => { globalThis.document = document; globalThis.Path2D = Path2D; });
  globalThis.Path2D = class { constructor(shape) { this.shape = shape; } };
  globalThis.document = { createElement: () => ({ getContext: () => ({
    isPointInPath: (path, x, y) => path.shape === 'circle' ? Math.hypot(x - 50, y - 50) <= 50 : true,
  }) }) };
  const { timelineIconFit } = await loadFrontend("export { timelineIconFit } from './src/components/issues/timelineIconFit';");
  const icon = (name, path) => ({prefix:'test',iconName:name,icon:[100,100,[],null,path]});
  assert.equal(timelineIconFit(icon('round', 'circle')), 1);
  const square = timelineIconFit(icon('square', 'square'));
  assert.ok(square > 0.7 && square < 0.72, `square fit: ${square}`);
});
