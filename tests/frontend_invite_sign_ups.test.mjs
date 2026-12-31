import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

const { signUpStatus, countSignUps, filterSignUps } = await loadFrontend("export * from './src/lib/inviteSignUps'");
const signUp = (id, status, username = id, extra = {}) => ({ id, used_at: null, status, accepted_invite: status === 'completed', username, ...extra });
const all = [signUp('Robin', 'completed'), signUp('Alex', 'failed'), signUp('Sam', 'running'), signUp('Kim', 'awaiting_payment'), signUp('Lou', 'cancelled'), signUp('none', 'pending', null)];
const ids = list => list.map(one => one.id);

test('each sign-up is under one filter, so the numbers add up', () => {
  assert.deepEqual(countSignUps(all), { all: 6, completed: 1, unfinished: 4, review: 1 });
  assert.deepEqual(ids(filterSignUps(all, 'completed', '')), ['Robin']);
  assert.deepEqual(ids(filterSignUps(all, 'review', '')), ['Alex']);
  assert.deepEqual(ids(filterSignUps(all, 'unfinished', '')), ['Sam', 'Kim', 'Lou', 'none']);
  assert.deepEqual(ids(filterSignUps(all, 'all', '')), ids(all));
});

test('search finds people by name within the filter', () => {
  assert.deepEqual(ids(filterSignUps(all, 'all', ' ALE ')), ['Alex']);
  assert.deepEqual(ids(filterSignUps(all, 'completed', 'alex')), []);
  assert.deepEqual(ids(filterSignUps(all, 'unfinished', 'none')), [], 'a sign-up without an account has no name to find');
});

test('a sign-up says how it went and whether it can be looked at', () => {
  assert.deepEqual([signUpStatus(all[1]).label, signUpStatus(all[1]).review], ['Needs review', true]);
  assert.equal(signUpStatus(all[3]).label, 'Waiting for payment');
  assert.equal(signUpStatus(signUp('p', 'completed', 'p', { plex_review_available: true })).review, true);
});
