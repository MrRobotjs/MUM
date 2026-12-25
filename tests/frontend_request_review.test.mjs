import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requestReview';");
const person = (extra = {}) => ({uuid: '0123abcd-0123-4abc-8abc-0123456789ab', name: 'member', ...extra});
const item = (extra = {}) => ({id: 3, media_type: 'movie', tmdb_id: 603, album_id: null, artist: null, title: 'The Matrix', year: 1999, poster_url: null, seasons: [], is_4k: false, status: 'pending', decline_reason: null,
  mine: false, following: false, followers: 1, revision: 2, created_at: '2026-12-06T10:00:00Z', updated_at: '2026-12-06T10:00:00Z',
  download: null, download_stage: null, requested_by: person(), decided_by: null, decided_at: null, failure: null, requested_again: null, searching: null, arr: null, options: null, ...extra});

test('Request review adapters', async t => {
  const a = await load();

  await t.test('requests carry who asked and who decided', () => {
    assert.deepEqual(a.parseReviewRequest(item()), item());
    const decided = item({status: 'declined', decided_by: person({name: 'admin'}), decided_at: '2026-12-06T11:00:00Z', decline_reason: 'No'});
    assert.deepEqual(a.parseReviewRequest(decided), decided);
    for (const bad of [item({requested_by: null}), item({requested_by: person({uuid: 'x'})}), item({decided_by: person({name: 7})}), item({status: 'lost'}), item({failure: 'x'.repeat(201)}), item({failure: undefined})])
      assert.throws(() => a.parseReviewRequest(bad));
    const failed = item({status: 'failed', failure: 'The server could not be reached'});
    assert.deepEqual(a.parseReviewRequest(failed), failed);
    const again = {...failed, requested_again: 'pending'};
    assert.deepEqual(a.parseReviewRequest(again), again);
    for (const requested_again of ['failed', 'lost', 1]) assert.throws(() => a.parseReviewRequest({...failed, requested_again}));
    assert.deepEqual(a.parseReviewPage({requests: [item()], next_before: null}), {requests: [item()], next_before: null});
  });

  await t.test('requests carry the server settings chosen with them', () => {
    const options = {app_id: 3, quality_profile_id: 4, root_folder: '/media', tags: [2]};
    assert.deepEqual(a.parseReviewRequest(item({options})), item({options}));
    const {options: _, ...old} = item();
    assert.equal(a.parseReviewRequest(old).options, null);
    for (const bad of [{...options, app_id: 0}, {...options, root_folder: ''}, {...options, tags: [0]}, 'options'])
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

  await t.test('sent requests say whether the Arr app has the files', () => {
    const sent = item({status: 'processing', arr: {kind: 'radarr', ready: true}});
    assert.deepEqual(a.parseReviewRequest(sent), sent);
    const {arr: _, ...old} = item();
    assert.equal(a.parseReviewRequest(old).arr, null);
    for (const bad of [{kind: 'readarr', ready: true}, {kind: 'sonarr', ready: 'yes'}, 'arr'])
      assert.throws(() => a.parseReviewRequest(item({status: 'processing', arr: bad})));
  });

  await t.test('paths, filters and reasons', () => {
    assert.equal(a.reviewPath('pending'), '/api/admin-requests?status=pending');
    assert.equal(a.reviewPath('all', {}, 40), '/api/admin-requests?status=all&before=40');
    assert.equal(a.REVIEW_FILTERS[0], 'all');
    assert.equal(a.declineReason('   '), null);
    assert.equal(a.declineReason('  Not yet. '), 'Not yet.');
  });

  await t.test('approve with options starts from the requested options or the server settings', () => {
    const server = (extra) => ({id: 1, name: 'Main', is_default: true, quality_profiles: [{id: 4, name: 'HD'}, {id: 7, name: 'UHD'}], root_folders: [{path: '/movies', free_space: 1}],
      tags: [{id: 2, label: 'mum'}], quality_profile_id: 4, root_folder: '/movies', default_tags: [2, 9], ...extra});
    // The server's own settings start the choices; what it no longer offers falls back.
    assert.deepEqual(a.approvalStart(server()), {app_id: 1, quality_profile_id: 4, root_folder: '/movies', tags: [2]});
    assert.deepEqual(a.approvalStart(server({quality_profile_id: 99, root_folder: '/gone'})), {app_id: 1, quality_profile_id: 4, root_folder: '/movies', tags: [2]});
    // The requester's choice starts the choices on its own server, as far as the server still offers it.
    const requested = {app_id: 1, quality_profile_id: 7, root_folder: '/movies', tags: []};
    assert.deepEqual(a.approvalStart(server(), requested), requested);
    assert.deepEqual(a.approvalStart(server(), {...requested, quality_profile_id: 99}), {app_id: 1, quality_profile_id: 4, root_folder: '/movies', tags: []});
    assert.deepEqual(a.approvalStart(server({id: 2}), requested), {app_id: 2, quality_profile_id: 4, root_folder: '/movies', tags: [2]});
    assert.equal(a.approvalServers, undefined, 'the server list comes filtered from the server');
    assert.equal(a.titleReviewPath({media_type: 'movie', tmdb_id: 603}), '/api/admin-requests?status=all&media_type=movie&tmdb_id=603');
    assert.equal(a.titleReviewPath({media_type: 'album', album_id: 'x-1'}), '/api/admin-requests?status=all&media_type=album&album_id=x-1');
  });

  await t.test('approving sends the options only when chosen', async () => {
    const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
    t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
    globalThis.window = {location: {origin: 'http://mum.test'}};
    const sent = [];
    globalThis.fetch = async r => { sent.push([new URL(r.url).pathname, await r.json()]); return Response.json({data: {status: 'approved'}}); };
    await a.approveRequest(item());
    await a.approveRequest(item(), {app_id: 3, quality_profile_id: 7, root_folder: '/uhd', tags: []});
    assert.deepEqual(sent, [['/api/admin-requests/3/approve', {revision: 2}], ['/api/admin-requests/3/approve', {revision: 2, options: {app_id: 3, quality_profile_id: 7, root_folder: '/uhd', tags: []}}]]);
    await assert.rejects(a.approveRequest(item(), {app_id: 3, quality_profile_id: null, root_folder: '/uhd', tags: []}));
    assert.equal(sent.length, 2);
  });

  await t.test('deletion uses the current preview and applies only the allowed app action', async t => {
    const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
    t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
    globalThis.window = {location: {origin: 'http://mum.test'}};
    const sent = [];
    const preview = {revision: 2, created_at: item().created_at, mode: 'ask', action: 'movie', app_name: 'Movies', can_remove: true, reason: '', blocked: false, token: 'preview'};
    let response = preview;
    globalThis.fetch = async r => {
      if (r.method === 'GET') {
        assert.equal(new URL(r.url).pathname, '/api/admin-requests/3/deletion');
        return Response.json({data: response});
      }
      assert.equal(r.method, 'POST');
      assert.equal(new URL(r.url).pathname, '/api/admin-requests/3/delete');
      sent.push(await r.json());
      return Response.json({data: {deleted: true}});
    };
    for (const [mode, allowed, chosen, remove] of [
      ['mum', true, true, false], ['both', true, false, true], ['ask', true, false, false],
      ['ask', true, true, true], ['ask', false, true, false],
    ]) {
      response = {...preview, mode, can_remove: allowed};
      const details = await a.fetchRequestDeletion(item());
      await a.deleteRequest(item(), details, chosen);
      assert.deepEqual(sent.pop(), {revision: 2, token: 'preview', remove_media: remove});
    }
    for (const bad of [{revision: 3}, {created_at: '2026-12-12T10:00:00Z'}, {action: 'album'}, {mode: 'unknown'}, {mode: 'both', can_remove: false}, {token: ''}, {blocked: null}, {can_remove: 'true'}]) {
      response = {...preview, ...bad};
      await assert.rejects(a.fetchRequestDeletion(item()));
    }
    response = {...preview, blocked: true, mode: 'both', can_remove: false, token: '', reason: 'Additional permission required.'};
    const blocked = await a.fetchRequestDeletion(item());
    assert.equal(blocked.reason, response.reason);
    await assert.rejects(a.deleteRequest(item(), blocked, true));
    await assert.rejects(a.deleteRequest(item({revision: 4}), preview, true));
    assert.equal(sent.length, 0);
    globalThis.fetch = async () => { sent.push(1); throw Error('Disconnected'); };
    await assert.rejects(a.deleteRequest(item(), preview, true), /Disconnected/);
    assert.equal(sent.length, 1);
  });

  await t.test('the newest sent request of each quality can be opened in its Arr app', () => {
    const requests = [item({id: 7}), item({id: 6, status: 'processing', is_4k: true}), item({id: 5, status: 'completed'}), item({id: 4, status: 'processing'}), item({id: 3, status: 'failed'})];
    assert.deepEqual(a.sentRequests(requests).map(r => r.id), [5, 6]);
    assert.deepEqual(a.sentRequests([item({id: 3})]), []);
  });

  await t.test('an Arr app page is only taken as a web address', async t => {
    const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
    t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
    globalThis.window = {location: {origin: 'http://mum.test'}};
    let data;
    globalThis.fetch = async () => Response.json({data});
    for (data of [{kind: 'radarr', app_name: 'Main', url: 'https://radarr.example.com/movie/603'}, {kind: 'sonarr', app_name: 'Main', url: null}])
      assert.deepEqual(await a.fetchRequestArrPage(a.requestArrPagePath(3)), data);
    for (data of [null, {kind: 'radarr', app_name: 'Main', url: 'javascript:alert(1)'}, {kind: 'other', app_name: 'Main', url: null}, {kind: 'radarr', url: null}])
      await assert.rejects(a.fetchRequestArrPage(a.requestArrPagePath(3)));
  });

  await t.test('deciding on several goes on past one that fails, and says which', async () => {
    const requests = [item({id: 1, title: 'Whalefall'}), item({id: 2, title: 'Dummy'}), item({id: 3, title: 'Severance'})];
    const tried = [], sent = [];
    const some = await a.decideAll(requests, async r => { tried.push(r.id); if (r.id === 2) throw Error('This request changed.'); }, n => sent.push(n));
    assert.deepEqual([tried, sent, some.done, some.failed.map(f => f.request.id)], [[1, 2, 3], [1, 2, 3], 2, [2]]);
    assert.equal(a.decidedLine(some, true), '2 approved, 1 couldn’t be approved. Dummy: This request changed.');
    assert.equal(a.decidedLine({done: 3, failed: []}, true), '3 requests approved.');
    assert.equal(a.decidedLine({done: 1, failed: []}, false), '1 request declined.');
    const failed = Array.from({length: 5}, (_, i) => ({request: item({title: `T${i}`}), reason: 'No'}));
    assert.equal(a.decidedLine({done: 0, failed}, false), '5 couldn’t be declined. T0: No. T1: No. T2: No. And 2 more.');
  });

  await t.test('requested seasons read as a line', () => {
    assert.equal(a.requestedSeasons([]), null);
    assert.equal(a.requestedSeasons([2]), 'Season 2');
    assert.equal(a.requestedSeasons([1, 2, 3]), 'Seasons 1, 2, 3');
    assert.equal(a.requestedSeasons([0]), 'Specials');
    assert.equal(a.requestedSeasons([0, 1]), 'Season 1 and Specials');
  });
});
