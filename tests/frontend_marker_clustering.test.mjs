import assert from 'node:assert/strict';
import test from 'node:test';
import { existsSync } from 'node:fs';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { bundleFrontend } from './frontendLoader.mjs';

const chrome = 'C:/Program Files/Google/Chrome/Application/chrome.exe';

test('streaming map groups and ungroups nearby sessions', { skip: !existsSync(chrome) && 'Local Chrome is required' }, async t => {
  const directory = await mkdtemp(path.join(tmpdir(), 'mum-clusters-'));
  t.after(async () => {
    if (path.dirname(path.resolve(directory)) === path.resolve(tmpdir())) await rm(directory, { recursive: true, force: true });
  });
  const source = `
    import React from 'react';
    import {createRoot} from 'react-dom/client';
    import {StreamingSessionsMap} from './src/components/streaming/StreamingSessionsMap';
    const errors=[]; window.addEventListener('error',e=>errors.push(e.message));
    const base={service_type:'plex',server_name:'Fixture',user:'Viewer',media_title:'Fixture',stream_detail:'Direct Play',is_transcode_calc:false,latitude:51.5,longitude:-0.1};
    createRoot(document.getElementById('root')).render(<StreamingSessionsMap sessions={[{...base,session_key:'one'},{...base,session_key:'two',longitude:-0.1001}]}/>);
    const wait=async(fn)=>{for(let i=0;i<150;i++){const value=fn();if(value)return value;await new Promise(r=>setTimeout(r,50));}throw Error('Timed out: '+JSON.stringify(errors)+' '+document.body.innerText)};
    (async()=>{try {
      await wait(()=>document.querySelector('.mum-map-cluster-icon'));
      const toggle=await wait(()=>document.querySelector('[aria-label="Toggle grouped map markers"]'));
      toggle.click();
      await wait(()=>!document.querySelector('.mum-map-cluster-icon')&&document.querySelectorAll('.leaflet-marker-icon').length>=2);
      toggle.click();
      await wait(()=>document.querySelector('.mum-map-cluster-icon'));
      document.body.insertAdjacentHTML('beforeend','<pre id="result">passed</pre>');
    } catch(e) {const el=document.createElement('pre');el.id='result';el.textContent=String(e);document.body.append(el)}})();`;
  const bundled = await bundleFrontend(source, { format: 'iife', mock: {
    filter: /contexts\/(AuthContext|ThemeContext)$|store\/authStore$|util\/apiClient$|hooks\/useServers$/,
    module: name => name.endsWith('AuthContext') ? 'export const useAuth=()=>({user:{uuid:"fixture"},isAdministrator:true,hasPermission:()=>true,hasAnyPermission:()=>true});'
      : name.endsWith('ThemeContext') ? 'export const useTheme=()=>({theme:"dark"});'
      : name.endsWith('authStore') ? 'const state={accessToken:"fixture"};export const getAccessToken=()=>state.accessToken;export const getAuthSnapshot=()=>state;export const subscribeToAuthStore=()=>()=>{};'
      : name.endsWith('useServers') ? 'export const useServers=()=>({servers:[]});'
      : `export const requestJson=async()=>({data:{revision:1,configured:true}});export const apiFetch=async()=>new Response(Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aM90AAAAASUVORK5CYII='),c=>c.charCodeAt(0)),{headers:{'Content-Type':'image/png'}});`,
  }});
  const css = await readFile(new URL('../frontend/node_modules/leaflet/dist/leaflet.css', import.meta.url), 'utf8');
  await writeFile(path.join(directory, 'fixture.js'), bundled);
  await writeFile(path.join(directory, 'index.html'), `<!doctype html><html><style>${css}\n.leaflet-container{height:350px!important;width:600px!important}</style><body><div id="root"></div><script src="fixture.js"></script></body></html>`);
  const run = spawnSync(chrome, ['--headless', '--disable-gpu', '--no-first-run', '--allow-file-access-from-files', '--disable-background-networking', `--user-data-dir=${path.join(directory, 'profile')}`, '--window-size=900,700', '--virtual-time-budget=15000', '--dump-dom', pathToFileURL(path.join(directory, 'index.html')).href], { encoding: 'utf8', timeout: 45000, windowsHide: true, maxBuffer: 10e6 });
  const result = run.stdout?.match(/<pre id="result">([^<]*)<\/pre>/)?.[1];
  assert.equal(result, 'passed', result ?? run.stderr);
});
