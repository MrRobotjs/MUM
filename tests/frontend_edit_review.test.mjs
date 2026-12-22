import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/editReview';export {featureChanges} from './src/lib/editFeatures';");
const receipt = (results, state = 'completed') => ({id: 'op', revision: '2', state, action: 'update_features', results, warnings: [], effects: [], summary: {}});
const row = (uuid, outcome, reason = '') => ({uuid, outcome, reason});

test('each account result reads as a plain word and, when it needs one, a sentence', async () => {
  const {accountResult} = await load();
  assert.deepEqual(accountResult('updated', 'SETTINGS_VERIFIED', 'Plex++'), {word: 'Changed', tone: 'done', sentence: null});
  assert.deepEqual(accountResult('unchanged', 'GRANT_UNCHANGED', 'Plex++'), {word: 'Already set', tone: 'same', sentence: null});
  const unsure = accountResult('unknown', 'REMOTE_UNVERIFIED', 'Plex++');
  assert.equal(unsure.word, 'Not confirmed');
  assert.match(unsure.sentence, /^Plex\+\+ didn't confirm the change/);
  assert.match(unsure.sentence, /won't send it again on its own/);
  assert.match(accountResult('failed', 'REMOTE_NOT_APPLIED', 'Jelly++').sentence, /^Jelly\+\+ still shows the old setting/);
  assert.match(accountResult('failed', 'provider_rejected', 'Jelly++').sentence, /^Jelly\+\+ refused the change/);
  assert.match(accountResult('skipped', 'protected_owner', 'Jelly++').sentence, /owner's account, which MUM never changes/);
  // A code without its own sentence still reads as words, never as a code.
  const other = accountResult('skipped', 'some_new_reason', 'Jelly++');
  assert.equal(other.word, 'Skipped');
  assert.doesNotMatch(other.sentence, /_/);
});

test('a card says Done only when every account changed or was already set', async () => {
  const {requestStatus} = await load();
  const done = {request: {label: 'x', ids: ['a', 'b'], intent: {action: 'update_features'}}, status: 'completed', receipt: receipt([row('a', 'updated'), row('b', 'unchanged')])};
  assert.deepEqual(requestStatus(done, ''), {label: 'Done', tone: 'done'});
  const mixed = {...done, receipt: receipt([row('a', 'updated'), row('b', 'updated'), row('c', 'failed', 'provider_rejected'), row('d', 'skipped', 'protected_owner')])};
  assert.deepEqual(requestStatus(mixed, ''), {label: '2 done · 1 not changed · 1 skipped', tone: 'failed'});
  const unsure = {...done, status: 'uncertain', receipt: receipt([row('a', 'unknown', 'REMOTE_UNVERIFIED')], 'needs_review')};
  assert.deepEqual(requestStatus(unsure, ''), {label: 'Not confirmed', tone: 'warning'});
  assert.deepEqual(requestStatus({...done, status: 'not_started', receipt: undefined}, ''), {label: 'Not sent', tone: 'skipped'});
  assert.deepEqual(requestStatus({...done, status: 'failed', receipt: undefined, message: 'Cancelled. Nothing was changed.'}, ''), {label: 'Not done', tone: 'failed'});
});

test('the results banner sums up every account in one sentence', async () => {
  const {resultSummary} = await load();
  const base = {request: {label: 'x', ids: [], intent: {action: 'update_features'}}};
  assert.deepEqual(resultSummary([{...base, status: 'completed', receipt: receipt([row('a', 'updated'), row('b', 'unchanged')])}]), {tone: 'done', title: 'All changes are done', text: 'MUM checked each server afterwards, and the new settings are in place.'});
  const summary = resultSummary([
    {...base, status: 'completed', receipt: receipt([row('a', 'updated'), row('b', 'updated'), row('c', 'failed', 'provider_rejected'), row('d', 'skipped', 'protected_owner')])},
    {...base, status: 'uncertain', receipt: receipt([row('e', 'unknown', 'REMOTE_UNVERIFIED')], 'needs_review')},
    {...base, status: 'not_started'},
  ]);
  assert.equal(summary.tone, 'warning');
  assert.equal(summary.title, 'Some changes need a look');
  assert.equal(summary.text, '2 accounts changed, 1 could not be confirmed, 1 was not changed, 1 was skipped and 1 change was not sent.');
});

test('a Features change shows each switch from its current value to the new one', async () => {
  const {featureChanges} = await load();
  const server = {serverId: 2, serverName: 'Plex++', serviceType: 'plex', accounts: [], settings: ['allow_downloads', 'allow_live_tv', 'plex_home', 'allow_4k_transcode'], current: {allow_downloads: true, allow_live_tv: 'mixed', plex_home: false, allow_4k_transcode: 'unknown'}};
  assert.deepEqual(featureChanges(server, {action: 'update_features', allow_downloads: false, allow_live_tv: true}), [{label: 'Downloads', from: 'On', to: 'Off'}, {label: 'Live TV', from: 'Mixed', to: 'On'}]);
  assert.deepEqual(featureChanges(server, {action: 'set_plex_home', plex_home: true}), [{label: 'Plex Home', from: 'Off', to: 'On'}]);
  assert.deepEqual(featureChanges(server, {action: 'set_4k_transcode', allow_4k_transcode: false}), [{label: '4K transcoding', from: 'Unknown', to: 'Off'}]);
});

test('an account still waiting when the connection dropped reads as not confirmed, never as not sent', async () => {
  const {resultRows, requestStatus} = await load();
  const lost = {request: {label: 'x', ids: ['a'], intent: {action: 'update_features'}}, status: 'uncertain', message: 'connection lost', receipt: receipt([row('a', 'pending')], 'prepared')};
  const [only] = resultRows(lost, 'Plex++');
  assert.equal(only.uuid, 'a');
  assert.equal(only.result.word, 'Not confirmed');
  assert.match(only.result.sentence, /won't send it again on its own/);
  assert.deepEqual(requestStatus(lost, 'Plex++'), {label: 'Not confirmed', tone: 'warning'});
  // An account that a finished run left alone keeps its own word.
  const finished = {...lost, status: 'completed', receipt: receipt([row('a', 'updated')])};
  assert.equal(resultRows(finished, 'Plex++')[0].result.word, 'Changed');
});

test('changes on the same server share one card, in the order they were made', async () => {
  const {reviewCardGroups} = await load();
  const on = (id, label) => ({label, ids: ['a'], intent: {action: 'x'}, server: {id, name: 'S' + id, serviceType: 'plex'}});
  const loose = label => ({label, ids: ['a'], intent: {action: 'x'}});
  assert.deepEqual(reviewCardGroups([on(1, 'Library access'), loose('Expiration'), on(2, 'Live TV'), on(1, 'Downloads'), loose('Purge protection')]), [[0, 3], [1], [2], [4]]);
  assert.deepEqual(reviewCardGroups([]), []);
});
