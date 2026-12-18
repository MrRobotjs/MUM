import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const m = await loadFrontend("export * from './src/lib/imageCache';");
const settings = () => ({limit_mb: 2048, revision: 4, usage_bytes: 10, available: true,
  servers: [{id: 7, name: 'Plex++', provider: 'plex', mode: 'global', limit_mb: 512, usage_bytes: 6}, {id: 9, name: 'Jelly++', provider: 'jellyfin', mode: 'override', limit_mb: 300, usage_bytes: 4}],
  tmdb: {mode: 'global', limit_mb: 1024, usage_bytes: 0}});

test('cache settings are read only when every row is valid', () => {
  assert.equal(m.parseCacheSettings(settings()).servers[1].mode, 'override');
  for (const broken of [
    {...settings(), limit_mb: 0},
    {...settings(), tmdb: {mode: 'sometimes', limit_mb: 1, usage_bytes: 0}},
    {...settings(), servers: [{...settings().servers[0], mode: 'per_server'}]},
    {...settings(), servers: [{...settings().servers[0], id: 0}]},
    {...settings(), revision: 0},
  ]) assert.throws(() => m.parseCacheSettings(broken));
});

test('changing a value back hides the save bar', () => {
  const saved = m.cacheForm(m.parseCacheSettings(settings()));
  const form = structuredClone(saved);
  form.servers[7] = {mode: 'disabled', limit: '512'};
  assert.equal(m.cacheFormChanged(form, saved), true);
  form.servers[7] = {mode: 'global', limit: '512'};
  assert.equal(m.cacheFormChanged(form, saved), false);
  form.limit = '4096';
  assert.equal(m.cacheFormChanged(form, saved), true);
});

test('only a row that overrides needs a limit of its own', () => {
  const data = m.parseCacheSettings(settings());
  const form = m.cacheForm(data);
  form.servers[7] = {mode: 'global', limit: ''};
  assert.equal(m.cacheFormProblem(form, {7: 'Plex++', 9: 'Jelly++'}), null);
  form.servers[7] = {mode: 'override', limit: ''};
  assert.match(m.cacheFormProblem(form, {7: 'Plex++', 9: 'Jelly++'}), /Plex\+\+/);
  form.servers[7] = {mode: 'override', limit: '64'};
  form.limit = '0';
  assert.match(m.cacheFormProblem(form, {}), /global limit/);
});

test('saving sends every row and keeps the last limit of rows that do not override', () => {
  const data = m.parseCacheSettings(settings());
  const form = m.cacheForm(data);
  form.limit = '4096';
  form.servers[7] = {mode: 'disabled', limit: 'abc'};
  form.servers[9] = {mode: 'override', limit: '700'};
  form.tmdb = {mode: 'override', limit: '128'};
  assert.deepEqual(m.cacheSaveBody(form, data), {revision: 4, limit_mb: 4096,
    servers: [{id: 7, mode: 'disabled', limit_mb: 512}, {id: 9, mode: 'override', limit_mb: 700}],
    tmdb: {mode: 'override', limit_mb: 128}});
});
