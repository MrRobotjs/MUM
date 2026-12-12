import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/keepSearching';");
const settings = (extra = {}) => ({enabled: true, missing_per_run: 1, upgrades_per_run: 0, interval_minutes: 15, hourly_cap: 20, monitored_only: true, skip_unreleased: true, release_delay_days: 0, forget_hours: 72, queue_limit: null, skip_tags: [9], search_by: 'season', schedule: [], ...extra});
const run = (extra = {}) => ({started_at: '2026-12-06T10:00:00.123456789Z', finished_at: '2026-12-06T10:00:01.5Z', missing_searched: 1, upgrades_searched: 1, code: 'searched', message: '', titles: ['Wanted A', 'Upgrade me (upgrade)'], ...extra});
const view = (extra = {}) => ({...settings(), server_id: 3, revision: 2, state: 'scheduled', next_run_at: '2026-12-06T10:15:00.000000000Z', last_finished_at: '2026-12-06T10:00:01.5Z', searches_24h: 2, runs: [run()], ...extra});

test('Keep searching adapters', async t => {
  const a = await load();

  await t.test('views are strict and copy only known fields', () => {
    assert.deepEqual(a.parseKeepSearching({...view(), extra: 1, runs: [{...run(), secret: 'x'}]}), view());
    assert.equal(a.parseKeepSearching(view({revision: 0, enabled: false, state: 'off', next_run_at: null, runs: []})).revision, 0);
    for (const bad of [view({state: 'waiting'}), view({hourly_cap: 0}), view({interval_minutes: 0}), view({queue_limit: -1}), view({skip_tags: [9, 9]}),
      view({search_by: 'movie'}), view({next_run_at: 'soon'}), view({runs: [run({code: 'odd'})]}), view({runs: [run({titles: ['x'.repeat(301)]})]}), view({server_id: 0})])
      assert.throws(() => a.parseKeepSearching(bad));
    assert.throws(() => a.parseKeepSearchingList({servers: [view(), view()]}));
    assert.equal(a.parseKeepSearchingList({servers: [view(), view({server_id: 4})]}).length, 2);
  });

  await t.test('values are checked before saving', () => {
    assert.equal(a.keepSearchingProblem('radarr', settings()), null);
    assert.match(a.keepSearchingProblem('radarr', settings({search_by: 'episode'})), /one movie/);
    assert.equal(a.keepSearchingProblem('sonarr', settings({search_by: 'episode'})), null);
    assert.match(a.keepSearchingProblem('sonarr', settings({missing_per_run: 0})), /at least one/);
    assert.equal(a.keepSearchingProblem('sonarr', settings({enabled: false, missing_per_run: 0})), null);
    assert.match(a.keepSearchingProblem('radarr', settings({hourly_cap: Number.NaN})), /outside/);
    assert.equal(a.keepSearchingProblem('radarr', settings({schedule: [{minute: 480, action: 'limit', limit: 10}]})), null);
    assert.match(a.keepSearchingProblem('radarr', settings({schedule: [{minute: 1440, action: 'enable', limit: 0}]})), /outside/);
    assert.match(a.keepSearchingProblem('radarr', settings({schedule: [{minute: 0, action: 'enable', limit: 0}, {minute: 0, action: 'disable', limit: 0}]})), /outside/);
  });

  await t.test('unsaved defaults always count as a change', () => {
    const saved = a.parseKeepSearching(view());
    assert.equal(a.keepSearchingChanged(saved, a.keepSearchingValues(saved)), false);
    assert.equal(a.keepSearchingChanged(saved, {...a.keepSearchingValues(saved), hourly_cap: 21}), true);
    assert.equal(a.keepSearchingChanged({...saved, revision: 0}, a.keepSearchingValues(saved)), true);
  });

  await t.test('summaries name what each run searches', () => {
    assert.equal(a.describeKeepSearching('radarr', settings({missing_per_run: 2, upgrades_per_run: 1})), '2 missing movies and 1 upgrade every 15 minutes, at most 20 an hour');
    assert.equal(a.describeKeepSearching('sonarr', settings({interval_minutes: 120})), '1 missing season every 2 hours, at most 20 an hour');
    assert.equal(a.describeKeepSearching('sonarr', settings({search_by: 'episode', interval_minutes: 1440, missing_per_run: 0, upgrades_per_run: 3})), '3 upgrades every day, at most 20 an hour');
  });
});
