import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requestReview';");
const person = (extra = {}) => ({uuid: '0123abcd-0123-4abc-8abc-0123456789ab', name: 'member', avatar_url: null, ...extra});
const item = (extra = {}) => ({id: 3, media_type: 'movie', tmdb_id: 603, title: 'The Matrix', year: 1999, poster_url: null, seasons: [], is_4k: false, status: 'pending', decline_reason: null,
  mine: false, following: false, followers: 1, revision: 2, created_at: '2026-12-06T10:00:00Z', updated_at: '2026-12-06T10:00:00Z',
  download: null, requested_by: person(), decided_by: null, decided_at: null, failure: null, searching: null, arr: null, options: null, ...extra});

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

  await t.test('requests carry the server settings chosen with them', () => {
    const options = {server_id: 3, quality_profile_id: 4, root_folder: '/media', tags: [2]};
    assert.deepEqual(a.parseReviewRequest(item({options})), item({options}));
    const {options: _, ...old} = item();
    assert.equal(a.parseReviewRequest(old).options, null);
    for (const bad of [{...options, server_id: 0}, {...options, root_folder: ''}, {...options, tags: [0]}, 'options'])
      assert.throws(() => a.parseReviewRequest(item({options: bad})));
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

  await t.test('approve with options starts from the requested options or the server settings', () => {
    const server = (extra) => ({id: 1, name: 'Main', is_default: true, quality_profiles: [{id: 4, name: 'HD'}, {id: 7, name: 'UHD'}], root_folders: [{path: '/movies', free_space: 1}],
      tags: [{id: 2, label: 'mum'}], quality_profile_id: 4, root_folder: '/movies', default_tags: [2, 9], ...extra});
    // The server's own settings start the choices; what it no longer offers falls back.
    assert.deepEqual(a.approvalStart(server()), {server_id: 1, quality_profile_id: 4, root_folder: '/movies', tags: [2]});
    assert.deepEqual(a.approvalStart(server({quality_profile_id: 99, root_folder: '/gone'})), {server_id: 1, quality_profile_id: 4, root_folder: '/movies', tags: [2]});
    // The requester's choice starts the choices on its own server, as far as the server still offers it.
    const requested = {server_id: 1, quality_profile_id: 7, root_folder: '/movies', tags: []};
    assert.deepEqual(a.approvalStart(server(), requested), requested);
    assert.deepEqual(a.approvalStart(server(), {...requested, quality_profile_id: 99}), {server_id: 1, quality_profile_id: 4, root_folder: '/movies', tags: []});
    assert.deepEqual(a.approvalStart(server({id: 2}), requested), {server_id: 2, quality_profile_id: 4, root_folder: '/movies', tags: [2]});
    assert.equal(a.approvalServers, undefined, 'the server list comes filtered from the server');
    assert.equal(a.titleReviewPath({media_type: 'movie', tmdb_id: 603}), '/api/admin-requests?status=all&media_type=movie&tmdb_id=603');
  });

  await t.test('approving sends the options only when chosen', async () => {
    const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
    t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
    globalThis.window = {location: {origin: 'http://mum.test'}};
    const sent = [];
    globalThis.fetch = async r => { sent.push([new URL(r.url).pathname, await r.json()]); return Response.json({data: {status: 'approved'}}); };
    await a.approveRequest(item());
    await a.approveRequest(item(), {server_id: 3, quality_profile_id: 7, root_folder: '/uhd', tags: []});
    assert.deepEqual(sent, [['/api/admin-requests/3/approve', {revision: 2}], ['/api/admin-requests/3/approve', {revision: 2, options: {server_id: 3, quality_profile_id: 7, root_folder: '/uhd', tags: []}}]]);
    await assert.rejects(a.approveRequest(item(), {server_id: 3, quality_profile_id: null, root_folder: '/uhd', tags: []}));
    assert.equal(sent.length, 2);
  });

  await t.test('the Manage panel lists the pending requests standard first, and what is downloading', () => {
    const download = {state: 'downloading', percent: 40, eta: null, downloads: 1};
    const requests = [item({id: 5, is_4k: true}), item({id: 4, status: 'approved', download}), item({id: 3}), item({id: 2, status: 'declined'})];
    assert.deepEqual(a.pendingRequests(requests).map(r => r.id), [3, 5]);
    assert.deepEqual(a.titleDownloads(requests).map(r => r.id), [4]);
    assert.deepEqual(a.pendingRequests([]), []);
  });

  await t.test('View Request names the 4K request only when both are pending', () => {
    assert.equal(a.decisionLabel('Approve', item(), false), 'Approve Request');
    assert.equal(a.decisionLabel('Decline', item({is_4k: true}), false), 'Decline Request');
    assert.equal(a.decisionLabel('Approve', item({is_4k: true}), true), 'Approve 4K Request');
    assert.equal(a.decisionLabel('Approve', item(), true), 'Approve Standard Request');
  });

  await t.test('requested seasons read as a line', () => {
    assert.equal(a.requestedSeasons([]), null);
    assert.equal(a.requestedSeasons([2]), 'Season 2');
    assert.equal(a.requestedSeasons([1, 2, 3]), 'Seasons 1, 2, 3');
    assert.equal(a.requestedSeasons([0]), 'Specials');
    assert.equal(a.requestedSeasons([0, 1]), 'Season 1 and Specials');
  });
});
