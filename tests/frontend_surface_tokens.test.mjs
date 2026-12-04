import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';

test('surface colors use semantic tokens in both themes', async () => {
 const css=await readFile(new URL('../frontend/src/index.css',import.meta.url),'utf8');
 assert.match(css,/--color-surface:\s*var\(--surface\)/);
 assert.match(css,/--color-surface-raised:\s*var\(--surface-raised\)/);
 assert.match(css,/--surface:\s*var\(--neutral-0\)/);
 assert.match(css,/--surface:\s*var\(--neutral-870\)/);
 // Dark theme layers step up from the canvas: page, panel, raised.
 assert.match(css,/--background:\s*var\(--neutral-925\)/);
 assert.match(css,/--surface-raised:\s*var\(--neutral-850\)/);
 assert.doesNotMatch(css,/--color-(?:card|popover)(?:-foreground)?:/);
});
