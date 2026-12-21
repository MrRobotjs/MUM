import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
import test from 'node:test';

// Every dialog has the same frame: a raised header bar with an icon, a body
// that alone scrolls, a raised footer bar that stays at the bottom, and a
// bottom sheet on a phone.
const root = new URL('../frontend/src/', import.meta.url);
const source = path => readFileSync(new URL(path, root), 'utf8');
const files = (dir = '') => readdirSync(new URL(dir, root), {withFileTypes: true}).flatMap(entry =>
  entry.isDirectory() ? files(`${dir}${entry.name}/`) : entry.name.endsWith('.tsx') ? [`${dir}${entry.name}`] : []);

test('the shared dialog frames its header, body and footer on every screen size', () => {
  const dialog = source('components/ui/responsive-dialog.tsx');
  assert.match(dialog, /const headerBar = "-mx-6 -mt-6 border-b border-border bg-surface-raised px-6 py-3 pr-12"/);
  assert.match(dialog, /const footerBar = "-mx-6 -mb-6 shrink-0 border-t border-border bg-surface-raised px-6 py-3"/);
  assert.match(dialog, /const bodyFrame = "min-h-0 flex-1 overflow-y-auto"/);
  // The desktop dialog is a column no taller than the screen, so only the body scrolls.
  assert.match(dialog, /className=\{cn\("flex max-h-\[85vh\] flex-col", dialogSizes\[size\], contentClassName\)\}/);
  // A phone gets the same bars in a bottom sheet.
  assert.match(dialog, /<SheetHeader className=\{cn\("gap-1\.5", backdrop \? [^:]+: cn\(headerBar, "rounded-t-xl"\)/);
  assert.match(dialog, /cn\("flex flex-col-reverse gap-2", footerBar, footerClassName, "rounded-b-none"\)/);
  assert.doesNotMatch(dialog, /max-h-\[70vh\]|stickyFooter/);
  // The icon sits centred beside the title and description, which stack.
  assert.match(dialog, /<div className="flex items-center gap-3">\s*<IconCircle icon=\{icon\} tone=\{tone\} \/>\s*<div className="flex min-w-0 flex-1 flex-col gap-1">\{text\}<\/div>/);
  assert.match(dialog, /const descriptionClassName = hideDescription \? "sr-only" : undefined/);
  assert.doesNotMatch(dialog, /pl-12|TitleRow/);
});

test('no screen builds a dialog of its own, and each dialog has an icon', () => {
  for (const path of files()) {
    if (path.startsWith('components/ui/')) continue;
    const text = source(path);
    assert.doesNotMatch(text, /<DialogContent\b/, `${path} uses the shared dialog`);
    for (const match of text.matchAll(/<ResponsiveDialog\b([\s\S]*?)\btitle=/g)) {
      const props = match[1];
      // A dialog names its icon, or (picture headers aside) draws it in its title.
      const titled = text.slice(match.index, match.index + match[0].length + 400);
      assert.ok(/\bicon=\{/.test(props) || /\bbackdrop=/.test(titled) || /rounded-full[^"]*"><FontAwesomeIcon|rounded-full [^"]*">\s*<FontAwesomeIcon|rounded-full bg-[^"]*"\s*>\s*<FontAwesomeIcon/.test(titled) || /stepTitles/.test(titled), `${path}: dialog without an icon`);
    }
  }
});

test('the frame is not repeated by hand', () => {
  for (const path of files()) {
    if (path.startsWith('components/ui/') || /EditUsersModal|InviteModal|DestinationEditor/.test(path)) continue;
    assert.doesNotMatch(source(path), /-mx-6 -mt-6 rounded-t-lg border-b border-border bg-surface-raised/, `${path} repeats the header bar`);
    assert.doesNotMatch(source(path), /\[&>p\]:sr-only/, `${path} hides its description with hideDescription`);
  }
});
