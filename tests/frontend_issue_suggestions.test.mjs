import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

test('similar issues show status, type badge, visibility, and title with year in order', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => {
    globalThis.MessageChannel = Original;
    delete globalThis.issueSuggestions;
    for (const channel of channels) { channel.port1.close(); channel.port2.close(); }
  });
  const app = await loadFrontend(`
    import React from 'react';
    import { renderToStaticMarkup } from 'react-dom/server';
    import { SimilarIssues } from './src/components/issues/SimilarIssues';
    export const render = () => renderToStaticMarkup(React.createElement(SimilarIssues, {
      subject: '', title: { media_type: 'movie', tmdb_id: 438631 },
    }));
  `, { mock: {
    filter: s => s === '@tanstack/react-router' || /library\/LibraryOverview$|contexts\/AlertContext$|hooks\/useIssues$/.test(s),
    module: s => s === '@tanstack/react-router' ? "import React from 'react';export const Link=p=>React.createElement('a',{href:'#'},p.children);"
      : /LibraryOverview$/.test(s) ? 'export const Poster=()=>null;'
      : /AlertContext$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
      : 'export const useSimilarIssues=()=>({data:globalThis.issueSuggestions});export const useRefreshIssues=()=>()=>{};',
  } });

  const issue = {id: 11, subject: 'Sound drops out', title: 'Dune', year: 2021, media_type: 'movie', kind: 'audio', status: 'open', progress: 'backlog', followers: 0};
  globalThis.issueSuggestions = [{...issue, visibility: 'private'}];
  const privateResult = app.render();
  assert.match(privateResult, /Backlog.*data-slot="badge"[^>]*>Audio<\/span>.*>Private<\/span>.*>Dune \(2021\)<\/span>/);

  globalThis.issueSuggestions = [{...issue, year: null, visibility: 'public'}];
  const publicResult = app.render();
  assert.match(publicResult, /Backlog.*data-slot="badge"[^>]*>Audio<\/span>.*data-slot="badge"[^>]*>Public<\/span>.*>Dune<\/span>/);
  assert.doesNotMatch(publicResult, /Dune \(/);
});
