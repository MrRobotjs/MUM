import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/discover';");
const poster = '/api/discover/images?p=tmdb%2Fw342%2Fposter.jpg&s=x&e=1&g=y';
const title = (extra = {}) => ({media_type: 'movie', tmdb_id: 603, tvdb_id: null, title: 'The Matrix', year: 1999, overview: 'A hacker.', poster_url: poster, availability: [{server: 'Plex Home', service_type: 'plex', color: '', library: 'Movies', link: null, is_4k: false}], request: null, request_4k: null, available_4k: false, blocked: false, ...extra});
const details = (extra = {}) => ({...title(), source: 'tmdb', backdrop_url: null, runtime: 136, rating: 8.2, status: 'Released', genres: ['Action'], cast: [{id: 6384, name: 'Keanu Reeves', character: 'Neo', profile_url: null}], trailer_url: 'https://www.youtube.com/watch?v=m8e-FF8MsqU', imdb_id: 'tt0133093', seasons: [],
  tagline: 'Welcome to the real world.', release_date: '1999-03-31', crew: [{id: 9340, job: 'Director', department: 'Directing', name: 'Lana Wachowski', profile_url: null}], studios: ['Village Roadshow'], budget: 63000000, revenue: null, recommendations: [],
  keywords: [{id: 1, name: 'hacker'}], original_language: 'en', countries: ['United States of America'], collection: null, streaming: [], blocked_reason: null, ...extra});
const place = (extra = {}) => ({server: 'x', service_type: 'plex', color: '', library: 'y', link: null, is_4k: false, ...extra});

test('Discover adapters', async t => {
  const a = await load();

  await t.test('results are strict and copy only known fields', () => {
    assert.deepEqual(a.parseDiscoverSearch({source: 'tmdb', page: 1, total_pages: 3, results: [{...title(), secret: 1}], extra: 2}), {source: 'tmdb', page: 1, total_pages: 3, results: [title()]});
    for (const bad of [title({media_type: 'person'}), title({tmdb_id: 0}), title({title: ''}), title({year: 1500}), title({poster_url: 'https://image.tmdb.org/t/p/w342/x.jpg'}),
      title({availability: [place({link: {server_id: 1, library_id: 0, media_id: 2}})]}), title({availability: [place({service_type: '../x'})]}),
      title({availability: [place({color: 'red'})]}), title({availability: [{server: 'x', library: 'y', link: null}]}), title({availability: [place({is_4k: 'yes'})]}), title({available_4k: undefined}), title({blocked: 'yes'})])
      assert.throws(() => a.parseDiscoverTitle(bad));
    assert.throws(() => a.parseDiscoverSearch({source: 'web', page: 1, total_pages: 1, results: []}));
    assert.equal(a.parseDiscoverTitle(title({availability: [place({link: {server_id: 1, library_id: 2, media_id: 3}})]})).availability[0].link.media_id, 3);
    assert.equal(a.parseDiscoverTitle(title({availability: [place({color: '#22C55E'})]})).availability[0].color, '#22C55E');
  });

  await t.test('a genre’s page is strict, and its lists keep only filters the pages have', () => {
    const parse = (...rows) => a.parseDiscoverGenre({genre: {id: 35, name: 'Comedy'}, rows}, 'movie');
    const row = (extra = {}) => ({id: 'satire', title: 'Satire', browse: {genres: '35,10749', keywords: '8201', votes_min: '200', other: 'x'}, results: [title()], ...extra});
    const page = parse(row({id: 'trending', browse: null}), row());
    assert.deepEqual(page.genre, {id: 35, name: 'Comedy'});
    assert.deepEqual(page.rows.map(r => r.browse), [null, {genre_match: 'all', genres: [35, 10749], keywords: [8201], votes_min: 200}]);
    for (const bad of [row({title: 5}), row({browse: 'x'}), row({results: null}), row({results: [{}]})]) assert.throws(() => parse(bad));
  });

  await t.test('a genre’s page is named and marked as part of its list', () => {
    assert.deepEqual([a.genrePageTitle('movie', 'Comedy'), a.genrePageTitle('movie', 'TV Movie'), a.genrePageTitle('tv', 'Anime')], ['Comedy Movies', 'TV Movies', 'Anime TV Shows']);
    assert.deepEqual([a.genreFilter(35), a.genreFilter(210024)], [{genres: [35]}, {anime: 'only'}]);
    assert.deepEqual([a.discoverNav('/discover/movies/genre/35').movies, a.discoverNav('/discover/tv/genre/35').tv, a.discoverNav('/discover/tv/35').tv], [true, true, false]);
  });

  await t.test('details accept only safe links', () => {
    assert.deepEqual(a.parseDiscoverDetails(details()), details());
    // Administrators see why a title is blocked.
    assert.equal(a.parseDiscoverDetails(details({blocked: true, blocked_reason: 'Not here'})).blocked_reason, 'Not here');
    assert.throws(() => a.parseDiscoverDetails(details({blocked: false, blocked_reason: 'Not here'})));
    assert.throws(() => a.parseDiscoverDetails(details({blocked: true, blocked_reason: 'x'.repeat(201)})));
    for (const bad of [details({trailer_url: 'https://evil.example/watch?v=abcdefg'}), details({trailer_url: 'javascript:alert(1)'}), details({imdb_id: 'nm123'}),
      details({rating: 11}), details({seasons: [{season_number: 1, name: 'S1', episode_count: -1, air_date: null}]}), details({backdrop_url: '//evil.example/x.jpg'})])
      assert.throws(() => a.parseDiscoverDetails(bad));
    const season = {season_number: 1, name: 'Season 1', episode_count: 10, air_date: '2011-04-17', available: true, available_4k: false};
    assert.deepEqual(a.parseDiscoverDetails(details({seasons: [season]})).seasons, [season]);
    assert.throws(() => a.parseDiscoverDetails(details({seasons: [{...season, available: 'yes'}]})));
    assert.throws(() => a.parseDiscoverDetails(details({seasons: [{...season, available_4k: undefined}]})));
  });

  await t.test('title page facts', () => {
    const page = a.parseDiscoverDetails(details({recommendations: [title({tmdb_id: 604, extra: 1})], cast: [{id: 6384, name: 'Keanu Reeves', character: 'Neo', profile_url: poster}]}));
    assert.deepEqual(page.recommendations, [title({tmdb_id: 604})]);
    assert.equal(page.cast[0].profile_url, poster);
    for (const bad of [details({cast: [{id: 1, name: 'K', character: '', profile_url: 'https://image.tmdb.org/x.jpg'}]}), details({cast: [{name: 'K', character: '', profile_url: null}]}), details({cast: [{id: -1, name: 'K', character: '', profile_url: null}]}), details({release_date: '1999'}), details({budget: -1}),
      details({crew: Array(501).fill({id: 0, job: 'Producer', department: 'Production', name: 'X', profile_url: null})}), details({crew: [{id: 0, job: 'Director', department: 'Directing', name: '', profile_url: null}]}),
      details({crew: [{id: 0, job: 'Director', department: 'Directing', name: 'X', profile_url: 'https://image.tmdb.org/x.jpg'}]}), details({cast: Array(201).fill({id: 0, name: 'K', character: '', profile_url: null})}), details({studios: ['x'.repeat(121)]}), details({recommendations: Array(21).fill(title())})])
      assert.throws(() => a.parseDiscoverDetails(bad));
    // Every job is its own entry: two directors stay two people.
    const crew = Array.from({length: 8}, (_, i) => ({id: i, job: i < 2 ? 'Director' : 'Writer', department: 'Writing', name: `P${i}`, profile_url: null}));
    assert.deepEqual(a.featuredCrew(crew).map(c => c.name), ['P0', 'P1', 'P2', 'P3', 'P4', 'P5']);
    assert.equal(a.parseDiscoverDetails(details({crew})).crew.length, 8);
    assert.equal(a.featuredCast(Array(30).fill({name: 'K'})).length, 20);
    assert.equal(a.describeMoney(63000000), '$63,000,000');
    assert.equal(a.describeMoney(null), null);
    assert.throws(() => a.parseDiscoverDetails(details({source: 'imdb'})));
    assert.equal(a.discoverDetailsPath({media_type: 'tv', tmdb_id: 1399, tvdb_id: 121361}, 'GB'), '/api/discover/tv/1399?region=GB&tvdb=121361');
    assert.equal(a.discoverDetailsPath({media_type: 'movie', tmdb_id: 603, tvdb_id: 5}, 'US'), '/api/discover/movie/603?region=US');
  });

  await t.test('tags, collection, streaming and links', () => {
    const logo = '/api/discover/images?p=tmdb%2Fw92%2Fnf.png&s=x&e=1&g=y';
    const page = a.parseDiscoverDetails(details({collection: {id: 2344, name: 'The Matrix Collection', backdrop_url: null, extra: 1}, streaming: [{name: 'Netflix', logo_url: logo, extra: 1}]}));
    assert.deepEqual(page.collection, {id: 2344, name: 'The Matrix Collection', backdrop_url: null});
    assert.deepEqual(page.streaming, [{name: 'Netflix', logo_url: logo}]);
    assert.deepEqual(page.keywords, [{id: 1, name: 'hacker'}]);
    assert.deepEqual(a.parseDiscoverDetails(details()).cast[0], {id: 6384, name: 'Keanu Reeves', character: 'Neo', profile_url: null});
    for (const bad of [details({keywords: Array(31).fill({id: 1, name: 'x'})}), details({keywords: ['hacker']}), details({keywords: [{id: 0, name: 'x'}]}), details({original_language: 'english'}), details({countries: 'US'}), details({collection: {id: 0, name: 'x', backdrop_url: null}}),
      details({streaming: [{name: 'Netflix', logo_url: 'https://image.tmdb.org/nf.png'}]}), details({streaming: undefined})])
      assert.throws(() => a.parseDiscoverDetails(bad));
    assert.equal(a.languageName('en'), 'English');
    assert.equal(a.languageName(''), null);
    assert.equal(a.tmdbScore(8.24), '82%');
    assert.equal(a.tmdbScore(null), null);
    assert.deepEqual(a.externalLinks({media_type: 'movie', tmdb_id: 603, tvdb_id: null, imdb_id: 'tt0133093'}).map(l => l.label), ['TMDB', 'IMDb', 'Trakt', 'Letterboxd']);
    assert.deepEqual(a.externalLinks({media_type: 'tv', tmdb_id: 1399, tvdb_id: 121361, imdb_id: null}).map(l => l.href),
      ['https://www.themoviedb.org/tv/1399', 'https://thetvdb.com/dereferrer/series/121361', 'https://trakt.tv/search/tmdb/1399?id_type=show']);
    const collection = {id: 2344, name: 'The Matrix Collection', overview: '', poster_url: null, backdrop_url: poster, parts: [title()]};
    assert.deepEqual(a.parseDiscoverCollection({...collection, extra: 1}), collection);
    assert.throws(() => a.parseDiscoverCollection({...collection, parts: [title({media_type: 'person'})]}));
    assert.equal(a.discoverCollectionPath(2344), '/api/discover/collection/2344');
  });

  await t.test('posters offer Request only for titles nobody has asked for', () => {
    assert.equal(a.posterRequestable(title({availability: []})), true);
    assert.equal(a.posterRequestable(title()), false);
    assert.equal(a.posterRequestable(title({availability: [], request: {status: 'pending', download_stage: null, seasons: [], season_states: [], mine: false}})), false);
    assert.equal(a.posterRequestable(title({availability: [], blocked: true})), false);
  });

  await t.test('poster and title page statuses', () => {
    assert.equal(a.posterStatus(title()), 'available');
    assert.equal(a.posterStatus(title({availability: [], request: {status: 'pending', download_stage: null, seasons: [], season_states: [], mine: true}})), 'pending');
    assert.equal(a.posterStatus(title({availability: [], request: {status: 'processing', download_stage: null, seasons: [], season_states: [], mine: false}})), 'searching');
    for (const [download_stage, stage] of [['downloading', 'downloading'], ['downloaded', 'almost_ready']])
      assert.equal(a.posterStatus(title({availability: [], request: {status: 'processing', download_stage, seasons: [], season_states: [], mine: false}})), stage);
    assert.equal(a.posterStatus(title({availability: []})), null);
    // Administrators see blocked titles marked; one on a server still shows it's there.
    assert.equal(a.posterStatus(title({availability: [], blocked: true, request: {status: 'pending', download_stage: null, seasons: [], season_states: [], mine: false}})), 'blocked');
    assert.equal(a.posterStatus(title({blocked: true})), 'available');
    assert.deepEqual(a.titleStatuses(details({availability: [], blocked: true})), [{status: 'blocked', label: 'Blocked'}]);
    const season = (n, available, available_4k = false) => ({season_number: n, name: `S${n}`, episode_count: 10, air_date: null, available, available_4k});
    assert.deepEqual(a.titleStatuses(details({media_type: 'tv', seasons: [season(0, false), season(1, true)]})), [{status: 'available', label: 'Available'}]);
    assert.deepEqual(a.titleStatuses(details({media_type: 'tv', seasons: [season(1, true), season(2, false)], request: {status: 'pending', download_stage: null, seasons: [2], season_states: [{season_number: 2, status: 'pending', download_stage: null}], mine: false}})),
      [{status: 'partial', label: 'Partially available'}, {status: 'pending', label: 'Pending'}]);
    assert.deepEqual(a.titleStatuses(details({availability: [], request: {status: 'approved', download_stage: null, seasons: [], season_states: [], mine: false}})), [{status: 'approved', label: 'Approved'}]);
    // 4K has its own pills: on a server in HD while the 4K request waits.
    assert.deepEqual(a.titleStatuses(details({request_4k: {status: 'pending', download_stage: null, seasons: [], season_states: [], mine: true}})), [{status: 'available', label: 'Available'}, {status: 'pending', label: '4K Pending'}]);
    assert.deepEqual(a.titleStatuses(details({available_4k: true})), [{status: 'available', label: 'Available'}, {status: 'available', label: '4K available'}]);
    assert.deepEqual(a.titleStatuses(details({media_type: 'tv', seasons: [season(1, true, true), season(2, true)]})),
      [{status: 'available', label: 'Available'}, {status: 'partial', label: '4K partially available'}]);
  });

  await t.test('request state never names who asked', () => {
    const state = {status: 'pending', download_stage: null, seasons: [1, 2], season_states: [{season_number: 1, status: 'pending', download_stage: null}, {season_number: 2, status: 'pending', download_stage: null}], mine: false, following: true};
    assert.deepEqual(a.parseDiscoverTitle(title({request: {...state, requested_by: 'someone'}})).request, state);
    assert.equal(a.parseDiscoverTitle({...title(), request: undefined}).request, null);
    for (const bad of [{...state, status: 'declined'}, {...state, mine: 1}, {...state, following: undefined}, {...state, seasons: [-1]}, {...state, download_stage: 'lost'}, {...state, season_states: undefined}, {...state, season_states: [{season_number: 1, status: 'declined'}]}, 'pending'])
      assert.throws(() => a.parseDiscoverTitle(title({request: bad})));
  });

  await t.test('search text and labels', () => {
    assert.equal(a.searchText('  matrix '), 'matrix');
    assert.equal(a.searchText('   '), null);
    assert.equal(a.searchText('x'.repeat(201)), null);
    assert.equal(a.discoverSearchPath('the matrix', 2), '/api/discover/search?query=the+matrix&page=2');
    assert.equal(a.discoverDetailsPath({media_type: 'tv', tmdb_id: 1399}, 'US'), '/api/discover/tv/1399?region=US');
    assert.equal(a.describeRuntime({media_type: 'movie', runtime: 136}), '2h 16m');
    assert.equal(a.describeRuntime({media_type: 'movie', runtime: 45}), '45m');
    assert.equal(a.describeRuntime({media_type: 'tv', runtime: 60}), '60 min episodes');
    assert.equal(a.describeSeasons([{season_number: 0, episode_count: 3}, {season_number: 1, episode_count: 10}, {season_number: 2, episode_count: 1}]), '2 seasons · 11 episodes');
    assert.equal(a.describeSeasons([{season_number: 0, episode_count: 3}]), null);
    assert.equal(a.availabilityLabel([]), null);
    assert.equal(a.availabilityLabel([{server: 'Plex Home', library: 'Movies'}, {server: 'Plex Home', library: '4K'}]), 'On Plex Home');
    assert.equal(a.availabilityLabel([{server: 'A', library: 'M'}, {server: 'B', library: 'M'}]), 'On 2 servers');
  });
});

test('Discover rows', async () => {
  const a = await load();
  assert.deepEqual(a.DISCOVER_LISTS.map(l => l.id), ['trending', 'popular-movies', 'popular-tv', 'upcoming']);
  assert.ok(a.DISCOVER_LISTS.every(l => !('description' in l)), 'rows show only their titles');
  assert.equal(a.discoverListPath('popular-tv'), '/api/discover/lists/popular-tv?page=1');
});

test('tag and person pages', async () => {
  const a = await load();
  assert.equal(a.discoverKeywordPath(2, 'tv', 3), '/api/discover/keyword/2?type=tv&page=3');
  assert.equal(a.discoverPersonPath(6384), '/api/discover/person/6384');
  const tagged = a.parseDiscoverKeywordPage({keyword: {id: 2, name: 'simulated reality', extra: 1}, page: 1, total_pages: 2, results: [title()]});
  assert.deepEqual(tagged, {keyword: {id: 2, name: 'simulated reality'}, page: 1, total_pages: 2, results: [title()]});
  for (const bad of [{keyword: {id: 0, name: 'x'}, page: 1, total_pages: 1, results: []}, {keyword: {id: 2, name: ''}, page: 1, total_pages: 1, results: []},
    {keyword: {id: 2, name: 'x'}, page: 501, total_pages: 1, results: []}, {keyword: {id: 2, name: 'x'}, page: 1, total_pages: 1, results: Array(41).fill(title())}])
    assert.throws(() => a.parseDiscoverKeywordPage(bad));

  const person = (extra = {}) => ({id: 6384, name: 'Keanu Reeves', biography: 'An actor.', birthday: '1964-09-02', deathday: null, place_of_birth: 'Beirut, Lebanon', known_for_department: 'Acting',
    also_known_as: ['Keanu'], profile_url: null, imdb_id: 'nm0000206', cast: [{...title(), role: 'Neo'}], crew: [], backdrops: ['/api/discover/images?ref=b'], ...extra});
  const page = a.parseDiscoverPerson({...person(), extra: 1});
  assert.deepEqual(page, person());
  for (const bad of [person({name: ''}), person({birthday: '1964'}), person({imdb_id: 'tt0133093'}), person({profile_url: 'https://image.tmdb.org/x.jpg'}),
    person({cast: [{...title(), role: 'x'.repeat(301)}]}), person({crew: Array(201).fill({...title(), role: ''})}), person({also_known_as: Array(11).fill('x')}), person({cast: [{...title(), role: 'Neo', tmdb_id: 0}]}),
    person({backdrops: ['https://image.tmdb.org/b.jpg']}), person({backdrops: Array(7).fill('/api/discover/images?ref=b')}), person({backdrops: undefined})])
    assert.throws(() => a.parseDiscoverPerson(bad));
  assert.equal(a.describeLifespan({birthday: '1964-09-02', deathday: null}, 'en-US'), 'Born September 2, 1964');
  assert.equal(a.describeLifespan({birthday: '1964-09-02', deathday: '2020-01-31'}, 'en-US'), 'September 2, 1964 – January 31, 2020');
  assert.equal(a.describeLifespan({birthday: null, deathday: '2020-01-31'}), null);
});
