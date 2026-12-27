import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const read = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('toasts move above the save bar while it shows', () => {
  assert.match(read('components/common/UnsavedChangesBar.tsx'), /useToastsAbove\(dirty, bar\)/);
  assert.match(read('hooks/useToastsAbove.ts'), /setProperty\('--toast-bottom'[\s\S]*removeProperty\('--toast-bottom'\)/);
  assert.match(read('components/ui/sonner.tsx'), /bottom: "var\(--toast-bottom, 24px\)"/);
});
