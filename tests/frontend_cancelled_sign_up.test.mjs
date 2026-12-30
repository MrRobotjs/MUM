import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

const { cancelledSignUp } = await loadFrontend("export * from './src/lib/cancelledSignUp'");
const servers = [{ id: 1, name: 'Media room', service_type: 'plex' }];
const step = { server_id: 1, remote_username: 'River82', remote_id: '123', stage: 'pending', cleanup_state: 'pending', resume_state: 'pending', manual_resolution_required: false };
const job = { status: 'cancelled', reservation_held: false, review_in_progress: false, steps: [step] };

test('a known Plex identity does not mean an invitation was sent', () => {
  const summary = cancelledSignUp(job, servers);
  assert.equal(summary.account, 'River82');
  assert.equal(summary.stoppedEarly, true);
  assert.deepEqual(summary.results.map(s => [s.name, s.plex, s.result]), [['Media room', true, 'Not sent']]);
});

test('only final cancellations with a released spot replace review controls', () => {
  for (const change of [{ status: 'failed' }, { status: 'completed' }, { reservation_held: true }, { review_in_progress: true }]) {
    assert.equal(cancelledSignUp({ ...job, ...change }, servers), null);
  }
});

test('one uncertain server rules out the all-clear for the whole sign-up', () => {
  for (const change of [{ stage: 'plex_invite_sending' }, { cleanup_state: 'unknown' }, { resume_state: 'failed' }, { manual_resolution_required: true }]) {
    const summary = cancelledSignUp({ ...job, steps: [step, { ...step, server_id: 2, ...change }] }, servers, 'Casey');
    assert.equal(summary.account, 'Casey');
    assert.equal(summary.stoppedEarly, false);
    assert.equal(summary.results[1].name, 'Server #2');
    assert.equal(summary.results[1].result, 'Check access');
  }
});

test('Plex receipts distinguish unsent invitations from uncertain and removed shares', () => {
  for (const state of ['prepared', 'send_uncertain', 'cancelled']) {
    const receipt = { ...job, plex_progress: { requires_review: false, operation_in_progress: false }, steps: [{ server_id: 1, plex: { state } }] };
    assert.equal(cancelledSignUp(receipt, servers).stoppedEarly, state === 'prepared');
    receipt.plex_progress.requires_review = true;
    assert.equal(cancelledSignUp(receipt, servers).stoppedEarly, false);
  }
});
