import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Discover and Requests draw every status as a solid pill in one set of
// status colours: one look on posters, title pages and requests.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('status badges on Discover and Requests come from one shared set', () => {
  for (const path of ['components/discover/DiscoverPosters.tsx', 'components/discover/RequestCard.tsx', 'components/discover/RequestRow.tsx', 'components/discover/RequestMenu.tsx', 'components/discover/RequestsToolbar.tsx', 'components/discover/SeasonList.tsx', 'components/discover/TitleRequest.tsx', 'components/arrApps/StuckDownloadRows.tsx', 'components/discover/ManageTitlePanel.tsx', 'components/discover/ApproveRequestDialog.tsx', 'pages/RequestsPage.tsx', 'pages/DiscoverTitlePage.tsx']) {
    const file = source(path);
    assert.doesNotMatch(file, /bg-(green|yellow|indigo|red|blue|purple|amber)-\d{3}/, `${path} picks its own colour`);
    assert.doesNotMatch(file, /STATUS_PILLS|STATUS_ICONS|SEASON_STATES|PosterBadge\(|const Pill\b/, `${path} keeps its own badge`);
  }
  const badges = source('components/discover/StatusBadges.tsx');
  // Solid fills with readable text: white on the dark fills, dark on amber.
  assert.match(badges, /success: 'bg-green-700 text-white',\s*warning: 'bg-amber-400 text-amber-950',\s*info: 'bg-blue-600 text-white',\s*danger: 'bg-red-600 text-white'/);
  assert.match(badges, /pending: \{ label: 'Pending', tone: 'warning' \}/);
  assert.match(badges, /completed: \{ label: 'Available', tone: 'success' \}/);
  assert.match(badges, /available: \{ tone: 'success', icon: faCheck \}/);
  // A poster's status circle is one size on every screen, with a small icon.
  // Font Awesome's own stylesheet outranks size utilities: the icon is 1em of the circle's font size.
  assert.match(badges, /'flex size-6 shrink-0 items-center justify-center rounded-full text-\[10px\] shadow-sm'/);
  assert.match(badges, /<FontAwesomeIcon icon=\{icon\} \/>/);
  assert.doesNotMatch(badges, /md:size-|uppercase|badgeTint/);
});

test('a request status renders as a solid pill in its status colour', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const {html} = await loadFrontend(`import React from 'react';import {renderToString} from 'react-dom/server';import {RequestStatusPill,MediaTypeBadge} from './src/components/discover/StatusBadges';
export const html={status:status=>renderToString(React.createElement(RequestStatusPill,{status})),type:kind=>renderToString(React.createElement(MediaTypeBadge,{kind}))};`);
  const pending = html.status('pending');
  assert.match(pending, /^<span class="[^"]*rounded-full[^"]*h-6[^"]*bg-amber-400 text-amber-950[^"]*"><span class="\[text-box:trim-both_cap_alphabetic\]">Pending<\/span><\/span>$/, 'label centred on its capitals');
  assert.doesNotMatch(pending, /<svg/, 'no icon in a labelled pill');
  assert.match(html.status('declined'), /bg-red-600 text-white[^"]*">[^>]*>Declined</);
  assert.match(html.status('completed'), /bg-green-700 text-white[^"]*">[^>]*>Available</);
  const movie = html.type('movie');
  assert.match(movie, /^<span class="[^"]*rounded-full[^"]*bg-primary text-primary-foreground[^"]*">[^>]*>Movie<\/span><\/span>$/);
});
