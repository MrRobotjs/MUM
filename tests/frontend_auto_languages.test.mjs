import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const calls = [];
globalThis.__autoLanguageCalls = calls;
const m = await loadFrontend("export * from './src/lib/autoLanguages';", {mock: {filter: /util\/apiClient$/, module: () => 'export const requestJson=async(url,init)=>{globalThis.__autoLanguageCalls.push([url,init]);return {data:null};};'}});

const saved = {
  server_id: 4, server_name: 'Plex', revision: 2, enabled: true, update_level: 'show', update_strategy: 'next', on_play: true, on_new_episodes: false,
  nightly: true, nightly_time: '02:00', skip_label: 'AL_IGNORE', state: 'idle', next_run_at: '2026-12-19T02:00:00Z', last_started_at: null, last_finished_at: null, last_code: '',
  changes: [{occurred_at: '2026-12-18T20:00:00Z', trigger: 'play', show: 'Fixture Show', user: 'Reader', audio: 'Japanese', subtitles: 'English', updated: 3}],
};

test('Auto Languages from the API is checked before use', () => {
  assert.deepEqual(m.parseAutoLanguages(saved), saved);
  // The Jobs list leaves out recent changes.
  const {changes, ...listed} = saved;
  assert.deepEqual(m.parseAutoLanguages(listed).changes, []);
  for (const broken of [null, {...saved, update_level: 'episode'}, {...saved, revision: -1}, {...saved, state: 'stuck'},
    {...saved, changes: [{...changes[0], trigger: 'other'}]}, {...saved, changes: 'none'}, {...saved, last_code: 'odd'}])
    assert.equal(m.parseAutoLanguages(broken), null);
});

test('the form shows a save only for real changes and explains bad values', () => {
  const values = m.autoLanguageValues(saved);
  assert.equal(m.autoLanguagesChanged(saved, values), false);
  assert.equal(m.autoLanguagesChanged(saved, {...values, nightly_time: '03:00'}), true);
  assert.equal(m.autoLanguagesProblem(values), null);
  assert.equal(m.autoLanguagesProblem({...values, skip_label: ''}), null);
  assert.match(m.autoLanguagesProblem({...values, nightly_time: '24:00'}), /time/);
  assert.match(m.autoLanguagesProblem({...values, skip_label: ' Skip'}), /spaces/);
  assert.match(m.autoLanguagesProblem({...values, skip_label: 'x'.repeat(101)}), /100/);
});

test('the nightly check state on the Jobs page', () => {
  assert.equal(m.autoLanguageJobState(saved), 'scheduled');
  assert.equal(m.autoLanguageJobState({...saved, enabled: false}), 'off');
  assert.equal(m.autoLanguageJobState({...saved, next_run_at: null}), 'paused');
  assert.equal(m.autoLanguageJobState({...saved, state: 'running'}), 'running');
});

test('saving sends the revision with the settings only', async () => {
  await m.saveAutoLanguages(saved, {...m.autoLanguageValues(saved), update_level: 'season'});
  const [url, init] = calls.at(-1);
  assert.equal(url, '/api/servers/4/auto-languages');
  assert.equal(init.method, 'PUT');
  assert.deepEqual(JSON.parse(init.body), {revision: 2, ...m.autoLanguageValues(saved), update_level: 'season'});
});
