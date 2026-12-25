import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const request = (over = {}) => ({status: 'pending', download_stage: null, seasons: [], season_states: [], mine: false, following: false, ...over});

test('request progress steps', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const {draw, requestSteps} = await loadFrontend(`import React from 'react';import {renderToString} from 'react-dom/server';import {RequestTracker} from './src/components/discover/RequestTracker';
export {requestSteps} from './src/lib/requestStage';
export const draw=title=>renderToString(React.createElement(RequestTracker,{title}));`, {mock: {
    filter: s => /users\/AccountSettings$/.test(s), module: () => 'export const SettingIcon=()=>null'}});
  const steps = (status, download_stage = null) => requestSteps({status, download_stage}).map(s => `${s.label}:${s.state}`).join(' ');

  await t.test('each stage sits at its step', () => {
    assert.equal(steps('pending'), 'Requested:done Pending:current Downloading:ahead Available:ahead');
    assert.equal(steps('approved'), 'Requested:done Approved:current Downloading:ahead Available:ahead');
    assert.equal(steps('processing'), 'Requested:done Approved:done Searching:current Available:ahead');
    assert.equal(steps('processing', 'downloading'), 'Requested:done Approved:done Downloading:current Available:ahead');
    assert.equal(steps('processing', 'downloaded'), 'Requested:done Approved:done Almost ready:current Available:ahead');
  });
  await t.test('no open request draws nothing', () => assert.equal(draw({media_type: 'movie', request: null, request_4k: null}), ''));
  await t.test('the first step says who asked and for which seasons', () => {
    const show = draw({media_type: 'tv', request: request({mine: true, seasons: [1, 2, 3]}), request_4k: null});
    assert.match(show, />by you<.*>Seasons 1–3</);
    assert.match(draw({media_type: 'movie', request: request({following: true}), request_4k: null}), />you’re following</);
    assert.doesNotMatch(draw({media_type: 'movie', request: request(), request_4k: null}), /by you|following/);
  });
  await t.test('a 4K request has its own labelled row', () => {
    const both = draw({media_type: 'movie', request: request({status: 'processing'}), request_4k: request()});
    assert.match(both, /aria-label="Standard request progress".*aria-label="4K request progress"/);
    assert.equal(both.match(/aria-current="step"/g).length, 2);
    const only = draw({media_type: 'movie', request: null, request_4k: request()});
    assert.match(only, /aria-label="4K request progress"/);
    assert.doesNotMatch(only, /Standard/);
    assert.doesNotMatch(draw({media_type: 'movie', request: request(), request_4k: null}), /Standard|4K/);
  });
});
