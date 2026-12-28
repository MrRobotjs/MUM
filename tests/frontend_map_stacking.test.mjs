import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { copyFile, mkdtemp, readdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { bundleFrontend } from './frontendLoader.mjs';

const chrome = 'C:/Program Files/Google/Chrome/Application/chrome.exe';

// Chrome may keep its profile open long after dumping the DOM. Wait for
// the complete result element, with a separate deadline for each viewport.
async function checkViewport(directory, name, width, height) {
  const browser = spawn(
    chrome,
    [
      '--headless',
      '--disable-gpu',
      '--no-first-run',
      '--allow-file-access-from-files',
      '--disable-background-networking',
      `--user-data-dir=${path.join(directory, name)}`,
      `--window-size=${width},${height}`,
      '--virtual-time-budget=10000',
      '--dump-dom',
      pathToFileURL(path.join(directory, 'index.html')).href,
    ],
    { windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'] },
  );
  let timer;
  try {
    const encoded = await new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(Error(`${name} produced no map result in 30 seconds`)), 30000);
      let html = '';
      browser.once('error', reject);
      browser.stdout.once('error', reject);
      browser.stdout.setEncoding('utf8');
      browser.stdout.on('data', (chunk) => {
        html += chunk;
        const result = html.match(/<pre id="result">([^<]+)<\/pre>/);
        if (result) resolve(result[1]);
        if (html.includes('</html>') || html.length > 10e6) reject(Error(`${name} DOM has no map result`));
      });
      browser.stdout.once('end', () => reject(Error(`${name} Chrome output ended without a result`)));
    });
    const result = JSON.parse(
      encoded.replaceAll('&amp;', '&').replaceAll('&gt;', '>').replaceAll('&lt;', '<'),
    );
    assert.equal(result.passed, true, result.error ?? name);
    assert.equal(result.dialog, name === 'desktop' ? 'dialog-content' : 'sheet-content');
    assert.equal(result.points, 25);
  } finally {
    clearTimeout(timer);
    browser.stdout.destroy();
    if (browser.exitCode === null) browser.kill();
  }
}

test(
  'saving a map key keeps the real desktop dialog and mobile sheet above Leaflet',
  {
    skip: !existsSync(chrome) && 'Local Chrome is required',
  },
  async (t) => {
    const directory = await mkdtemp(path.join(tmpdir(), 'mum-map-stacking-'));
    t.after(() => rm(directory, { recursive: true, force: true, maxRetries: 6, retryDelay: 150 }));
    await writeFixture(directory);
    await checkViewport(directory, 'desktop', 1280, 900);
    await checkViewport(directory, 'mobile', 390, 844);
  },
);

async function writeFixture(directory) {
  const entry = `
import React from 'react';
import { createRoot } from 'react-dom/client';
import { StreamingSessionsMap } from './src/components/streaming/StreamingSessionsMap';
window.fixtureErrors = [];
window.addEventListener('error', (e) => window.fixtureErrors.push(e.message));
const session = {
  session_key: 'fixture',
  service_type: 'plex',
  server_name: 'Fixture',
  user: 'Viewer',
  media_title: 'Fixture',
  stream_detail: 'Direct Play',
  is_transcode_calc: false,
  latitude: 51.5,
  longitude: -0.1,
};
createRoot(document.getElementById('root')).render(<StreamingSessionsMap sessions={[session]} />);
const pause = () => new Promise((resolve) => setTimeout(resolve, 50));
const wait = async (fn) => {
  for (let n = 0; n < 100; n++) {
    const v = fn();
    if (v) return v;
    await pause();
  }
  throw Error(
    'Timed out waiting for fixture UI: ' +
      document.body.innerText.slice(0, 1200) +
      ' errors: ' +
      JSON.stringify(window.fixtureErrors),
  );
};
(async () => {
  try {
    const setup = await wait(() =>
      [...document.querySelectorAll('button')].find((b) => b.textContent === 'Set up map key'),
    );
    setup.click();
    const input = await wait(() => document.querySelector('#carto-basemap-key'));
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'fixture-key');
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await pause();
    const save = [...document.querySelectorAll('button')].find((b) => b.textContent === 'Save map key');
    if (save.disabled) throw Error('Save did not accept fixture key');
    save.click();
    const map = await wait(() => document.querySelector('.leaflet-container'));
    await wait(() => map.querySelector('.leaflet-tile-pane'));
    await new Promise((r) => setTimeout(r, 500));
    const dialog = document.querySelector('[role=dialog]');
    if (!dialog) throw Error('Setup closed unexpectedly');
    // Animations are off in the fixture page (paint order is what is checked, and
    // headless virtual time can stall them); still measure only once the dialog is fully
    // inside the window and has stopped moving (after the fixed pause above it may
    // not have started moving yet, or still be mid-animation on a busy machine).
    let lastRect = '';
    for (let n = 0; n < 100; n++) {
      const r = dialog.getBoundingClientRect(),
        key = [r.left, r.top, r.width, r.height].map((v) => v.toFixed(1)).join(),
        inside = r.top >= 0 && r.left >= 0 && r.bottom <= innerHeight + 1 && r.right <= innerWidth + 1;
      if (inside && key === lastRect) break;
      lastRect = key;
      await new Promise((r) => setTimeout(r, 50));
    }
    // Radix disables background pointer events; enable only hit-testing of the map
    // to measure paint order rather than accepting that modal input guard as proof.
    map.style.pointerEvents = 'auto';
    const a = map.getBoundingClientRect(),
      b = dialog.getBoundingClientRect();
    const left = Math.max(a.left, b.left, 0) + 4,
      right = Math.min(a.right, b.right, innerWidth) - 4,
      top = Math.max(a.top, b.top, 0) + 4,
      bottom = Math.min(a.bottom, b.bottom, innerHeight) - 4;
    if (right <= left || bottom <= top) throw Error('Fixture must overlap map and dialog');
    let points = 0;
    for (let row = 0; row < 5; row++)
      for (let col = 0; col < 5; col++) {
        const x = left + (col * (right - left)) / 4,
          y = top + (row * (bottom - top)) / 4;
        const hit = document.elementFromPoint(x, y);
        if (!dialog.contains(hit)) throw Error('Map paints above dialog: ' + (hit?.className ?? 'none'));
        points++;
      }
    const result = document.createElement('pre');
    result.id = 'result';
    result.textContent = JSON.stringify({
      passed: true,
      width: innerWidth,
      height: innerHeight,
      dialog: dialog.dataset.slot,
      points,
    });
    document.body.append(result);
  } catch (e) {
    const result = document.createElement('pre');
    result.id = 'result';
    result.textContent = JSON.stringify({ passed: false, error: String(e) });
    document.body.append(result);
  }
})();
`;
  await writeFile(
    path.join(directory, 'fixture.js'),
    await bundleFrontend(entry, {
      mock: {
        filter: /contexts\/(AuthContext|ThemeContext)$|store\/authStore$|util\/apiClient$/,
        module: (path) =>
          ((a) => {
            if (a.path.endsWith('AuthContext'))
              return { contents: 'export const useAuth=()=>({user:{uuid:"fixture"},isAdministrator:true,hasPermission:()=>true,hasAnyPermission:()=>true});' };
            if (a.path.endsWith('ThemeContext'))
              return { contents: 'export const useTheme=()=>({theme:"dark"});' };
            if (a.path.endsWith('authStore'))
              return {
                contents:
                  'const state={accessToken:"fixture-session"};export const getAccessToken=()=>state.accessToken;export const getAuthSnapshot=()=>state;export const subscribeToAuthStore=()=>()=>{};',
              };
            return {
              contents: `let configured=false,revision=1;export const requestJson=async(path,options={})=>{if(path!=='/api/settings/streaming-map')throw Error('Unexpected fixture API');if(options.method==='PUT'){configured=true;revision++;}return {data:{revision,configured}}};export const apiFetch=async()=>new Response(Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aM90AAAAASUVORK5CYII='),c=>c.charCodeAt(0)),{headers:{'Content-Type':'image/png'}});`,
            };
          })({ path }).contents,
      },
      format: 'iife',
    }),
  );
  const assets = path.resolve(import.meta.dirname, '../server/dist/assets');

  const css = (await readdir(assets)).find((n) => n.startsWith('index-') && n.endsWith('.css'));
  await copyFile(path.join(assets, css), path.join(directory, 'app.css'));
  await writeFile(
    path.join(directory, 'index.html'),
    '<!doctype html><html class="dark"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="app.css"><style>@media(max-width:767px){#root{padding-top:350px}}*,*::before,*::after{animation:none!important;transition:none!important}</style><body><div id="root"></div><script src="fixture.js"></script></body></html>',
  );
}
