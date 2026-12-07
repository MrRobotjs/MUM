import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/tmdbSettings';");
const view = (extra = {}) => ({revision: 2, source: 'own', built_in: true, can_edit: true, updated_at: '2026-12-06T10:00:00.000000000Z', ...extra});
const token = 'eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJmaXh0dXJlIn0.c2lnbmF0dXJlLWZpeHR1cmU';

test('TMDB settings adapters', async t => {
  const a = await load();

  await t.test('settings are strict and never carry a key', () => {
    assert.deepEqual(a.parseTMDBSettings({...view(), api_key: token}), view());
    for (const bad of [view({source: 'theirs'}), view({revision: 0}), view({source: 'built_in', built_in: false}), view({can_edit: 'yes'})])
      assert.throws(() => a.parseTMDBSettings(bad));
  });

  await t.test('keys are checked by shape before saving', () => {
    assert.equal(a.tmdbKeyProblem(` ${token} `), null);
    assert.equal(a.tmdbKeyProblem('0123456789abcdef0123456789abcdef'), null);
    assert.match(a.tmdbKeyProblem(''), /Paste/);
    assert.match(a.tmdbKeyProblem('0123456789ABCDEF0123456789ABCDEF'), /doesn’t look/);
    assert.match(a.tmdbKeyProblem('eyJ.short.x'), /doesn’t look/);
  });
});
