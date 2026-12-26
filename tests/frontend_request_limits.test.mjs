import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requestLimits';");
const limits = (extra = {}) => ({movie_limit: 5, movie_days: 7, season_limit: null, season_days: 7, album_limit: null, album_days: 7, ...extra});

test('Request limit adapters', async t => {
  const a = await load();

  await t.test('limits are strict and copy only known fields', () => {
    assert.deepEqual(a.parseDefaultLimits({...limits(), revision: 3, extra: 1}), {...limits(), revision: 3});
    for (const bad of [limits({movie_limit: 0}), limits({movie_limit: 1001}), limits({movie_days: 0}), limits({season_days: 366}), limits({season_limit: '5'}), limits({album_limit: 0}), limits({album_days: 0})])
      assert.throws(() => a.parseDefaultLimits({...bad, revision: 1}));
    const user = a.parseUserLimits({custom: true, revision: 2, limits: limits(), plan: null, defaults: limits({movie_limit: null}), exempt: false, used: {movies: 1, seasons: 4, albums: 2}});
    assert.deepEqual(user, {custom: true, revision: 2, limits: limits(), plan: null, defaults: limits({movie_limit: null}), exempt: false, used: {movies: 1, seasons: 4, albums: 2}});
    assert.throws(() => a.parseUserLimits({custom: true, revision: 2, limits: null, plan: null, defaults: limits(), exempt: false, used: {movies: 0, seasons: 0, albums: 0}}));
    const onPlan = {custom: false, revision: 0, limits: null, plan: {name: 'VIP', limits: limits({movie_limit: 20})}, defaults: limits(), exempt: false, used: {movies: 0, seasons: 0, albums: 0}};
    assert.deepEqual(a.inheritedLimits(a.parseUserLimits(onPlan)), {from: 'Plan VIP', limits: limits({movie_limit: 20})});
    assert.deepEqual(a.inheritedLimits(a.parseUserLimits({...onPlan, plan: null})), {from: 'Default', limits: limits()});
    assert.throws(() => a.parseUserLimits({...onPlan, plan: {name: 'VIP', limits: null}}));
    assert.deepEqual(a.parseAllowance({exempt: false, movies: {limit: 5, days: 7, used: 2}, seasons: null, albums: null}), {exempt: false, movies: {limit: 5, days: 7, used: 2}, seasons: null, albums: null});
    assert.throws(() => a.parseAllowance({exempt: false, movies: {limit: 5, days: 7, used: -1}, seasons: null, albums: null}));
  });

  await t.test('values are checked before saving', () => {
    assert.equal(a.limitsProblem(limits()), null);
    assert.match(a.limitsProblem(limits({movie_limit: Number.NaN})), /1 to 1,000/);
    assert.match(a.limitsProblem(limits({season_days: 400})), /1 to 365/);
  });

  await t.test('limits and allowances read as sentences', () => {
    assert.equal(a.describeLimits(limits()), '5 movies every 7 days · no limit on seasons · no limit on albums');
    assert.equal(a.describeLimits(limits({movie_limit: 1, movie_days: 1, season_limit: 10, season_days: 30})), '1 movie a day · 10 seasons every 30 days · no limit on albums');
    assert.equal(a.describeLimits(limits({movie_limit: null, album_limit: 3})), 'No limit on movies · no limit on seasons · 3 albums every 7 days');
    assert.equal(a.describeLimits(limits({movie_limit: null})), 'No limits');
    assert.deepEqual(a.describeAllowance({exempt: false, movies: {limit: 5, days: 7, used: 2}, seasons: {limit: 10, days: 30, used: 10}, albums: {limit: 2, days: 7, used: 1}}),
      ['3 of 5 movie requests left this week', 'No season requests left; 10 every 30 days', '1 of 2 album requests left this week']);
    assert.deepEqual(a.describeAllowance({exempt: false, movies: null, seasons: {limit: 1, days: 1, used: 0}, albums: null}), ['1 of 1 season request left today']);
    assert.deepEqual(a.describeAllowance({exempt: true, movies: null, seasons: null, albums: null}), []);
  });

  await t.test('one type of request has a line and what is left', () => {
    const allowance = {exempt: false, movies: {limit: 5, days: 7, used: 7}, seasons: {limit: 10, days: 30, used: 4}};
    assert.deepEqual(a.allowanceFor(allowance, 'movie'), {text: 'No movie requests left; 5 every 7 days', left: 0});
    assert.deepEqual(a.allowanceFor(allowance, 'season'), {text: '6 of 10 season requests left in 30 days', left: 6});
    assert.equal(a.allowanceFor({...allowance, movies: null}, 'movie'), null);
    assert.equal(a.allowanceFor({...allowance, exempt: true}, 'season'), null);
    assert.equal(a.allowanceFor(undefined, 'season'), null);
  });
});
