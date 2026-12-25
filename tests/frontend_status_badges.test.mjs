import assert from 'node:assert/strict';
import {readdirSync, readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Discover and Requests draw every status as a solid pill in one set of
// status colours: one look on posters, title pages and requests.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('every status and type badge takes its colour from one place', () => {
  const files = ['discover', 'arrApps'].flatMap(folder => readdirSync(new URL(`../frontend/src/components/${folder}`, import.meta.url)).map(name => `components/${folder}/${name}`));
  files.push(...readdirSync(new URL('../frontend/src/pages', import.meta.url)).filter(name => /^(Discover|Request|Arr)/.test(name)).map(name => `pages/${name}`));
  const solid = /bg-(amber|yellow|orange|green|emerald|teal|sky|blue|indigo|violet|purple|pink|red)-[6-9]00\b/;
  assert.deepEqual(files.filter(path => solid.test(source(path))), ['components/discover/StatusBadges.tsx', 'components/arrApps/ArrMark.tsx'], 'a page or part picks its own badge colour');
  const badges = source('components/discover/StatusBadges.tsx');
  assert.equal(badges.match(new RegExp(solid, 'g')).length, 4, 'only STATUS_FILLS names colours');
  // A poster's status circle is one size on every screen, with a small icon.
  // Font Awesome's own stylesheet outranks size utilities: the icon is 1em of the circle's font size.
  assert.match(badges, /'flex size-6 shrink-0 items-center justify-center rounded-full text-\[10px\] shadow-sm'/);
  assert.match(badges, /<FontAwesomeIcon icon=\{icon\} \/>/);
  assert.doesNotMatch(badges, /md:size-|uppercase|badgeTint/);
});

test('badges say the same in the same colour wherever they are', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const {draw} = await loadFrontend(`import React from 'react';import {renderToString} from 'react-dom/server';import * as badges from './src/components/discover/StatusBadges';
export const draw=(name,props,children)=>renderToString(React.createElement(badges[name],props,children));`, {mock: {
    filter: s => /users\/AccountSettings$/.test(s), module: () => 'export const SettingIcon=()=>null'}});
  const status = (status, download_stage = null) => draw('RequestStatusPill', {request: {status, download_stage}});
  const pending = status('pending');
  assert.match(pending, /^<span title="Waiting for approval\." class="[^"]*rounded-full[^"]*h-6[^"]*bg-amber-700 text-white[^"]*"><span class="\[text-box:trim-both_cap_alphabetic\]">Pending<\/span><\/span>$/, 'label centred on its capitals');
  assert.doesNotMatch(pending, /<svg/, 'no icon in a labelled pill');
  const looks = [
    [status('approved'), 'blue-600', 'Approved'], [status('processing'), 'blue-600', 'Searching'],
    [status('processing', 'downloading'), 'blue-600', 'Downloading'], [status('processing', 'downloaded'), 'blue-600', 'Almost ready'],
    [status('completed'), 'green-700', 'Available'], [status('declined'), 'red-600', 'Declined'], [status('failed'), 'red-600', 'Failed'],
    [draw('SeasonStatusBadge', {state: 'pending'}), 'amber-700', 'Pending'], [draw('SeasonStatusBadge', {state: 'searching'}), 'blue-600', 'Searching'],
    [draw('SeasonStatusBadge', {state: 'available'}), 'green-700', 'Available'],
    [draw('StuckBadge', {tone: 'warning'}, 'Stuck'), 'amber-700', 'Stuck'],
    // A type takes the colour of its Arr app.
    [draw('MediaTypeBadge', {kind: 'movie'}), 'amber-700', 'Movie'], [draw('MediaTypeBadge', {kind: 'tv'}), 'sky-700', 'Show'], [draw('AlbumTypeBadge', {type: 'EP'}), 'emerald-700', 'EP'],
  ];
  for (const [html, colour, label] of looks) assert.match(html, new RegExp(`bg-${colour} text-white[^"]*">[^>]*>${label}<`));
  for (const [name, colour, icon] of [['pending', 'amber-700', 'clock'], ['approved', 'blue-600', 'thumbs-up'], ['searching', 'blue-600', 'magnifying-glass'], ['downloading', 'blue-600', 'arrow-down'], ['almost_ready', 'blue-600', 'hourglass-half'], ['available', 'green-700', 'check'], ['blocked', 'red-600', 'ban']]) {
    const circle = draw('StatusIcon', {status: name, label: name});
    assert.match(circle, new RegExp(`bg-${colour} text-white`));
    assert.match(circle, new RegExp(`data-icon="${icon}"|fa-${icon}`));
  }
});
