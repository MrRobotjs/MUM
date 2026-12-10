import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requestReview';");
const person = (extra = {}) => ({uuid: '0123abcd-0123-4abc-8abc-0123456789ab', name: 'member', avatar_url: null, ...extra});
const item = (extra = {}) => ({id: 3, media_type: 'movie', tmdb_id: 603, title: 'The Matrix', year: 1999, poster_url: null, seasons: [], status: 'pending', decline_reason: null,
  mine: false, following: false, followers: 1, revision: 2, created_at: '2026-12-06T10:00:00Z', updated_at: '2026-12-06T10:00:00Z',
  requested_by: person(), decided_by: null, decided_at: null, failure: null, searching: null, arr: null, ...extra});

test('Request review adapters', async t => {
  const a = await load();

  await t.test('requests carry who asked and who decided', () => {
    assert.deepEqual(a.parseReviewRequest(item()), item());
    const decided = item({status: 'declined', decided_by: person({name: 'admin', avatar_url: '/api/avatars/1?s=x'}), decided_at: '2026-12-06T11:00:00Z', decline_reason: 'No'});
    assert.deepEqual(a.parseReviewRequest(decided), decided);
    for (const bad of [item({requested_by: null}), item({requested_by: person({uuid: 'x'})}), item({decided_by: person({avatar_url: 'https://evil.example/a.png'})}), item({status: 'lost'}), item({failure: 'x'.repeat(201)}), item({failure: undefined})])
      assert.throws(() => a.parseReviewRequest(bad));
    const failed = item({status: 'failed', failure: 'The server could not be reached'});
    assert.deepEqual(a.parseReviewRequest(failed), failed);
    assert.deepEqual(a.parseReviewPage({requests: [item()], next_before: null}), {requests: [item()], next_before: null});
  });

  await t.test('sent requests say how they were searched', () => {
    const searching = {sent_at: '2026-12-06T12:00:00Z', searches: 2, last_searched_at: '2026-12-07T12:00:00Z', keep_searching: true, still_searching: false};
    const sent = item({status: 'processing', searching});
    assert.deepEqual(a.parseReviewRequest(sent), sent);
    // Older replies without the field read as not searching.
    const {searching: _, ...old} = item();
    assert.equal(a.parseReviewRequest(old).searching, null);
    for (const bad of [{...searching, sent_at: 'soon'}, {...searching, searches: -1}, {...searching, searches: 1.5}, {...searching, last_searched_at: 7}, {...searching, keep_searching: 'yes'}, {...searching, still_searching: undefined}, 'searching'])
      assert.throws(() => a.parseReviewRequest(item({status: 'processing', searching: bad})));
  });

  await t.test('sent requests say whether Radarr or Sonarr has the files', () => {
    const sent = item({status: 'processing', arr: {kind: 'radarr', ready: true}});
    assert.deepEqual(a.parseReviewRequest(sent), sent);
    const {arr: _, ...old} = item();
    assert.equal(a.parseReviewRequest(old).arr, null);
    for (const bad of [{kind: 'lidarr', ready: true}, {kind: 'sonarr', ready: 'yes'}, 'arr'])
      assert.throws(() => a.parseReviewRequest(item({status: 'processing', arr: bad})));
  });

  await t.test('paths, filters and reasons', () => {
    assert.equal(a.reviewPath('pending'), '/api/admin-requests?status=pending');
    assert.equal(a.reviewPath('all', 40), '/api/admin-requests?status=all&before=40');
    assert.equal(a.REVIEW_FILTERS[0], 'all');
    assert.equal(a.declineReason('   '), null);
    assert.equal(a.declineReason('  Not yet. '), 'Not yet.');
  });
});
