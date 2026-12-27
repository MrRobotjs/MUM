import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('a font size keeps the line height set before it', async () => {
  const {cn} = await loadFrontend("export {cn} from './src/lib/utils';");
  assert.equal(cn('leading-none font-semibold', 'mb-1 text-xl'), 'leading-none font-semibold mb-1 text-xl');
  assert.equal(cn('leading-none', 'text-lg/7'), 'text-lg/7');
  assert.equal(cn('px-6 leading-none', 'px-4 leading-tight'), 'px-4 leading-tight');
});
