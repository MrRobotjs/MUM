import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';

// The invite form's section content sits straight in the scrolling column, and
// each service group clips its servers to its rounded corners.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('invite form sections have no wrapping card', () => {
  const form = source('components/invites/InviteModal.tsx');
  assert.doesNotMatch(form, /rounded-lg border border-border bg-surface p-4">\{activeSection\.content\}/);
  assert.match(form, /<div>\{activeSection\.content\}<\/div>/);
});

test('service groups keep their rounded corners around selected servers', () => {
  const form = source('components/invites/InviteModal.tsx');
  assert.match(form, /<div key=\{serviceType\} className="overflow-hidden rounded-md border bg-background\/60">/);
});

test('saving with no server shakes the dialog like the unsaved-close warning', () => {
  const form = source('components/invites/InviteModal.tsx');
  assert.match(form, /import \{ shake, useUnsavedWarning \} from '@\/hooks\/useUnsavedWarning';/);
  assert.match(form, /if \(selectedServerIds\.size === 0\) \{\s*setMissingServer\(true\);\s*setSection\('servers'\);\s*shake\(dialogTarget\.current\);\s*return;/);
  const hook = source('hooks/useUnsavedWarning.ts');
  assert.match(hook, /export function shake\(element: HTMLElement \| null\)/);
  assert.match(hook, /setTimeout\(\(\) => setWarning\(false\), 2500\)\s*shake\(target\.current\)/, 'the close warning uses the same shake');
});
