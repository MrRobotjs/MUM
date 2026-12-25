import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requests';");
const poster = '/api/discover/images?p=tmdb%2Fw342%2Fa.jpg&s=sig&e=1&g=x';
const request = (extra = {}) => ({id: 7, media_type: 'tv', tmdb_id: 1399, album_id: null, artist: null, title: 'Thrones', year: 2011, poster_url: poster, seasons: [1, 2], is_4k: false, status: 'pending',
  decline_reason: null, mine: true, following: false, followers: 2, revision: 1, created_at: '2026-12-06T10:00:00Z', updated_at: '2026-12-06T10:00:00Z', download: null, download_stage: null, ...extra});
const download = (extra = {}) => ({percent: 45, state: 'downloading', eta: '2026-12-10T13:12:00Z', downloads: 1, ...extra});

const albumId = '0da340a0-6ad7-4fc2-a272-6f94393a7831';
const album = (extra = {}) => request({media_type: 'album', tmdb_id: null, album_id: albumId, artist: 'Frank Ocean', title: 'Blonde', seasons: [], ...extra});

test('Request adapters', async t => {
  const a = await load();

  await t.test('an album is known by its MusicBrainz ID', () => {
    assert.deepEqual(a.parseMediaRequest(album()), album());
    for (const bad of [album({album_id: 'x'}), album({tmdb_id: 603}), album({artist: 7}), request({album_id: albumId}), request({artist: 'x'})])
      assert.throws(() => a.parseMediaRequest(bad));
    const title = a.requestableAlbum({id: albumId, title: 'Blonde', artist: 'Frank Ocean', type: 'Album', year: 2016, cover_url: null, availability: [], request: null});
    assert.deepEqual(a.titleRef(title), {media_type: 'album', album_id: albumId});
    assert.deepEqual(a.titleRef(request()), {media_type: 'tv', tmdb_id: 1399});
    assert.deepEqual(a.behalfInput(title, [], 'u'), {media_type: 'album', album_id: albumId, on_behalf_of: 'u'});
    assert.equal(a.requestPermission('album'), 'request_music');
    assert.equal(a.autoApproves((name) => name === 'auto_approve_music', 'album', false), true);
  });

  await t.test('requests are strict and carry no requester names', () => {
    assert.deepEqual(a.parseMediaRequest({...request(), requested_by: 'uuid', follower_names: ['x']}), request());
    for (const bad of [request({status: 'lost'}), request({poster_url: 'https://evil.example/a.jpg'}), request({seasons: [1001]}), request({mine: 'yes'}),
      request({followers: -1}), request({decline_reason: 'x'.repeat(501)}), request({id: 0}), request({media_type: 'book'}), request({is_4k: undefined}),
      request({download: undefined}), request({download: download({percent: 101})}), request({download: download({state: 'seeding'})}), request({download: download({eta: 'soon'})}),
      request({download: download({downloads: 0})}), request({download_stage: 'lost'})])
      assert.throws(() => a.parseMediaRequest(bad));
    assert.deepEqual(a.parseRequestPage({requests: [request()], next_before: 7}), {requests: [request()], next_before: 7});
    assert.throws(() => a.parseRequestPage({requests: Array(26).fill(request()), next_before: null}));
  });

  await t.test('downloads say how far along they are', () => {
    const sent = request({status: 'processing', download: {...download(), release: 'x'}});
    assert.deepEqual(a.parseMediaRequest(sent).download, download());
    const now = Date.parse('2026-12-10T13:00:00Z');
    assert.equal(a.describeDownload(download(), now), 'Downloading 45% · about 12 min left');
    assert.equal(a.describeDownload(download({eta: '2026-12-10T15:30:00Z', downloads: 3}), now), 'Downloading 3 files, 45% · about 2 h 30 min left');
    assert.equal(a.describeDownload(download({eta: '2026-12-13T13:00:00Z'}), now), 'Downloading 45% · about 3 days left');
    assert.equal(a.describeDownload(download({eta: '2026-12-10T12:59:00Z'}), now), 'Downloading 45% · almost done');
    assert.equal(a.describeDownload(download({eta: null, state: 'queued', percent: 0}), now), 'Queued in the download client');
    assert.equal(a.describeDownload(download({state: 'stalled'}), now), 'Stalled at 45%');
    assert.equal(a.describeDownload(download({state: 'importing', percent: 100}), now), 'Downloaded, importing');
    assert.equal(a.describeDownload(download({state: 'import_failed', percent: 100}), now), 'Downloaded, but the import failed');
  });

  await t.test('people you can request for', () => {
    const uuid = '0123abcd-0123-4abc-8abc-0123456789ab';
    const allowance = {exempt: false, movies: {limit: 3, days: 7, used: 1}, seasons: null, albums: null};
    // People show their MUM avatar: no picture comes with them, and nothing else they carry is kept.
    const person = (extra = {}) => ({uuid, name: 'Sam', allowance, email: 'secret', ...extra});
    assert.deepEqual(a.parseRequesters({people: [person(), person({avatar_url: '/api/user-avatars/1?s=x'})]}), [{uuid, name: 'Sam', allowance}, {uuid, name: 'Sam', allowance}]);
    for (const bad of [{people: [person({uuid: 'x'})]}, {people: [person({name: ''})]},
      {people: [person({allowance: {}})]}, {people: Array(21).fill(person())}, {}])
      assert.throws(() => a.parseRequesters(bad));
    assert.equal(a.requestersPath('movie', false, ' sam smith '), '/api/requests/requesters?media_type=movie&is_4k=0&search=sam+smith');
    assert.equal(a.requestersPath('tv', true, ''), '/api/requests/requesters?media_type=tv&is_4k=1&search=');
  });

  await t.test('server choices for Advanced Requests', () => {
    const server = (extra = {}) => ({id: 3, name: 'Main', is_default: true, quality_profiles: [{id: 4, name: 'HD'}, {id: 6, name: '4K'}],
      root_folders: [{path: '/media', free_space: 1024}], tags: [{id: 2, label: 'mum'}], quality_profile_id: 4, root_folder: '/media', default_tags: [2], ...extra});
    assert.deepEqual(a.parseAdvancedRequests({apps: [{...server(), url: 'http://secret', api_key: 'k'}]}), [server()], 'addresses and keys are dropped');
    for (const bad of [{apps: [server({id: 0})]}, {apps: [server({quality_profiles: [{id: 'x', name: 'HD'}]})]}, {apps: [server({root_folders: [{path: '', free_space: 1}]})]},
      {apps: [server({default_tags: [0]})]}, {}])
      assert.throws(() => a.parseAdvancedRequests(bad));
    assert.equal(a.advancedRequestsPath('tv', true), '/api/requests/advanced?media_type=tv&is_4k=1');
    assert.deepEqual(a.optionsStart(server()), {app_id: 3, quality_profile_id: 4, root_folder: '/media', tags: [2]});
    assert.deepEqual(a.optionsStart(server({quality_profile_id: 9, root_folder: '/gone', default_tags: [2, 7]})), {app_id: 3, quality_profile_id: 4, root_folder: '/media', tags: [2]},
      'what the server no longer offers falls back to its first profile and folder');

    const one = server({quality_profiles: [{id: 4, name: 'HD'}], tags: []});
    assert.deepEqual(a.advancedRequestChoices([one], null), {options: a.optionsStart(one), server: one, fields: {server: false, profile: false, folder: false, tags: false}, shown: false, changed: false},
      'nothing to choose hides Advanced');
    const second = server({id: 5, name: 'Other', is_default: false, root_folders: [{path: '/a', free_space: 1}, {path: '/b', free_space: 2}]});
    const both = a.advancedRequestChoices([second, one], null);
    assert.equal(both.server, one, 'starts on the default server');
    assert.deepEqual(both.fields, {server: true, profile: false, folder: false, tags: false});
    assert.equal(both.shown, true);
    const picked = {app_id: 5, quality_profile_id: 6, root_folder: '/b', tags: [2]};
    assert.deepEqual(a.advancedRequestChoices([second, one], picked), {options: picked, server: second, fields: {server: true, profile: true, folder: true, tags: true}, shown: true, changed: true});
    assert.equal(both.changed, false, 'the default server untouched sends nothing');
    assert.equal(a.advancedRequestChoices([second, one], a.optionsStart(one)).changed, false, 'choosing what was already there sends nothing');
    assert.equal(a.advancedRequestChoices([second, one], a.optionsStart(second)).changed, true, 'another server is a change');
    const shrunk = server({id: 5, name: 'Other', is_default: false, quality_profiles: [{id: 4, name: 'HD'}], tags: []});
    assert.deepEqual(a.advancedRequestChoices([shrunk, one], picked).options, {app_id: 5, quality_profile_id: 4, root_folder: '/media', tags: []},
      'a profile, folder or tag the server no longer offers falls back to its own settings');
    assert.equal(a.advancedRequestChoices([one], picked).options.app_id, 3, 'a choice for an app no longer offered starts over');
    assert.deepEqual(a.advancedRequestChoices([], null), {options: null, server: undefined, fields: {server: false, profile: false, folder: false, tags: false}, shown: false, changed: false});
  });

  await t.test('auto-approve follows the kind and quality', () => {
    const holds = (...names) => (name) => names.includes(name);
    assert.equal(a.autoApproves(holds('auto_approve_movies'), 'movie', false), true);
    assert.equal(a.autoApproves(holds('auto_approve_movies'), 'movie', true), false);
    assert.equal(a.autoApproves(holds('auto_approve_4k_series'), 'tv', true), true);
    assert.equal(a.autoApproves(holds('auto_approve_series'), 'movie', false), false);
  });

  await t.test('requests for someone else', () => {
    const details = {seasons: [{season_number: 1, name: 'Season 1', episode_count: 10, available: true, available_4k: false}, {season_number: 2, name: 'Season 2', episode_count: 8, available: false, available_4k: false}],
      request: {status: 'pending', download_stage: null, season_states: [{season_number: 2, status: 'pending', download_stage: null}], mine: false, seasons: [2]}, request_4k: null};
    // Only seasons nobody has or has asked for can be requested, for anyone.
    assert.deepEqual(a.openSeasons(details), [], 'requested and available seasons are not open');
    assert.deepEqual(a.openSeasons(details, true), [1, 2], 'in 4K only 4K copies and 4K requests count');
    assert.equal(a.behalfSeasons, undefined);
    assert.equal(a.behalfCost, undefined);
    assert.deepEqual(a.behalfInput({media_type: 'movie', tmdb_id: 603, tvdb_id: null}, [], 'u', {fourK: true, ignoreLimit: true}),
      {media_type: 'movie', tmdb_id: 603, on_behalf_of: 'u', is_4k: true, ignore_limit: true});
    assert.deepEqual(a.behalfInput({media_type: 'movie', tmdb_id: 603, tvdb_id: null}, [], 'u'), {media_type: 'movie', tmdb_id: 603, on_behalf_of: 'u'});
    assert.deepEqual(a.behalfInput({media_type: 'tv', tmdb_id: 1399, tvdb_id: 121361}, [2, 3], 'u'), {media_type: 'tv', tmdb_id: 1399, tvdb_id: 121361, seasons: [2, 3], on_behalf_of: 'u'});
    assert.equal(a.behalfInput({media_type: 'tv', tmdb_id: 1399, tvdb_id: null}, [], 'u'), null);
  });

  await t.test('pages of your own requests', () => {
    assert.equal(a.myRequestsPath(), '/api/requests?scope=mine');
    assert.equal(a.myRequestsPath({}, 42), '/api/requests?scope=mine&before=42');
  });

  await t.test('who can cancel or leave', () => {
    assert.equal(a.canWithdraw(request()), true);
    assert.equal(a.canWithdraw(request({status: 'approved'})), false);
    assert.equal(a.canWithdraw(request({status: 'approved', mine: false, following: true})), true);
    // A follow is only ever left; nobody takes a cancelled request over.
    assert.deepEqual(Object.keys(a.CANCEL_MESSAGES).sort(), ['cancelled', 'unfollowed']);
    // Follow is offered on someone else's open request, to people who could request it.
    const open = {status: 'pending', download_stage: null, season_states: [], seasons: [], mine: false, following: false};
    assert.equal(a.canFollow(open, true), true);
    assert.equal(a.canFollow(open, false), false, 'needs permission to request it');
    assert.equal(a.canFollow({...open, mine: true}, true), false, 'your own request');
    assert.equal(a.canFollow({...open, following: true}, true), false, 'already following');
    assert.equal(a.canFollow(null, true), false, 'nothing requested');
  });

  await t.test('seasons and badges', () => {
    assert.equal(a.describeRequestedSeasons([]), null);
    assert.equal(a.describeRequestedSeasons([3]), 'Season 3');
    assert.equal(a.describeRequestedSeasons([1, 2, 4]), 'Seasons 1–2, 4');
    assert.equal(a.describeRequestedSeasons([5, 3, 1, 2, 0]), 'Seasons 1–3, 5 and Specials');
    assert.equal(a.describeRequestedSeasons([0]), 'Specials');
    assert.equal(a.describeRequestedSeasons([0, 1]), 'Season 1 and Specials');
    const seasons = [0, 1, 2].map(n => ({season_number: n, name: `S${n}`, episode_count: 5, air_date: null, available: n === 1, available_4k: n === 2}));
    assert.deepEqual(a.seasonChoices({seasons, request: {status: 'pending', download_stage: null, season_states: [{season_number: 2, status: 'pending', download_stage: null}], seasons: [2], mine: false}, request_4k: null}).map(c => c.state), ['open', 'available', 'pending']);
    assert.deepEqual(a.seasonChoices({seasons, request: null, request_4k: null}).map(c => c.state), ['open', 'available', 'open']);
    // In 4K only 4K copies and the 4K request count.
    assert.deepEqual(a.seasonChoices({seasons, request: {status: 'pending', download_stage: null, season_states: [{season_number: 0, status: 'pending', download_stage: null}], seasons: [0], mine: false}, request_4k: {status: 'pending', download_stage: null, season_states: [{season_number: 1, status: 'pending', download_stage: null}], seasons: [1], mine: true}}, true).map(c => c.state),
      ['open', 'pending', 'available']);
    assert.equal(a.requestPermission('movie'), 'request_movies');
    assert.equal(a.requestPermission('tv'), 'request_series');
    assert.equal(a.requestPermission('movie', true), 'request_4k_movies');
    assert.equal(a.requestPermission('tv', true), 'request_4k_series');
  });
});
