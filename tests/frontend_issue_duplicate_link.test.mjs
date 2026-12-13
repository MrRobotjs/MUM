import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';

test('the duplicate number alone is linked on the detail badge', async t => {
 const Original=globalThis.MessageChannel, channels=[]; globalThis.MessageChannel=class extends Original { constructor(){ super(); channels.push(this); } }; t.after(()=>{globalThis.MessageChannel=Original; for(const channel of channels){channel.port1.close(); channel.port2.close();}});
 const app = await loadFrontend(`import React from 'react'; import {renderToStaticMarkup} from 'react-dom/server'; import {IssueStatusPill} from './src/components/issues/IssueCard'; export const render=(link)=>renderToStaticMarkup(React.createElement(IssueStatusPill,{status:'duplicate',duplicateOf:42,linkDuplicate:link}));`, {mock:{filter:s=>s==='@tanstack/react-router',module:()=>`import React from 'react'; export const Link=({children})=>React.createElement('a',{href:'/issues/42'},children);`}});
 const html=app.render(true);
 assert.match(html, /Duplicate of\s*<a[^>]*>#42<\/a>/);
 assert.doesNotMatch(app.render(false), /<a\b/);
});
