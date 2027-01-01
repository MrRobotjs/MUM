import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('Discover browse adapters', async t => {
  const a = await loadFrontend("export * from './src/lib/discover';");

  await t.test('the sort in the address is kept only when known', () => {
    assert.deepEqual(a.browseSearch({sort: 'rating-asc', junk: 1}), {sort: 'rating-asc'});
    assert.deepEqual(a.browseSearch({sort: 'bogus'}), {});
    assert.deepEqual([a.browseSearch({q: ' up '}), a.browseSearch({q: 1917}), a.browseSearch({q: ' '})], [{q: 'up'}, {q: '1917'}, {}]);
    assert.deepEqual(a.browseSearch({}), {});
  });

  await t.test('pages are asked for by number', () => {
    assert.equal(a.discoverBrowsePath('tv', {sort: 'release-desc'}, 3), '/api/discover/browse/tv?sort=release-desc&page=3');
    assert.equal(a.discoverBrowsePath('movie', {}, 1), '/api/discover/browse/movie?page=1');
    assert.equal(a.discoverListPath('trending', 2), '/api/discover/lists/trending?page=2');
    assert.equal(a.discoverListPath('trending'), '/api/discover/lists/trending?page=1');
  });

  await t.test('sorts are labelled for the kind', () => {
    const movie = a.browseSorts('movie').map((s) => s.label);
    const tv = a.browseSorts('tv').map((s) => s.label);
    assert.equal(movie[0], 'Popularity Descending');
    assert.ok(movie.includes('Release Date Descending') && tv.includes('First Air Date Descending'));
    assert.ok(tv.includes('Title (A-Z) Ascending') && tv.includes('Title (Z-A) Descending') && tv.includes('TMDB Rating Descending'));
    assert.equal(movie.length, 8);
  });

  await t.test('the sidebar marks the Discover page being viewed', () => {
    const none = {inDiscover: false, home: false, movies: false, tv: false, music: false};
    assert.deepEqual(a.discoverNav('/discover'), {inDiscover: true, home: true, movies: false, tv: false, music: false});
    assert.deepEqual(a.discoverNav('/discover/movies'), {inDiscover: true, home: false, movies: true, tv: false, music: false});
    assert.deepEqual(a.discoverNav('/discover/tv'), {inDiscover: true, home: false, movies: false, tv: true, music: false});
    assert.deepEqual(a.discoverNav('/discover/tv/1399'), {inDiscover: true, home: true, movies: false, tv: false, music: false});
    assert.deepEqual(a.discoverNav('/discover/list/trending'), {inDiscover: true, home: true, movies: false, tv: false, music: false});
    assert.equal(a.discoverNav('/discover/music/genre/r%26b').music, true);
    assert.deepEqual(a.discoverNav('/discover/music'), {inDiscover: true, home: false, movies: false, tv: false, music: true});
    assert.deepEqual(a.discoverNav('/discoverable'), none);
    assert.deepEqual(a.discoverNav('/admin/users'), none);
  });

  await t.test('filters in the address are kept only when valid', () => {
    assert.deepEqual(a.browseSearch({genres: '28,12', status: [0, 3], runtime_min: 60, runtime_max: '180', score_min: 6.5, language: 'en', rating: 'PG-13', studio: 420, from: '2020-01-01', providers: '8', watch_region: 'GB', junk: 'x'}),
      {genres: [28, 12], status: [0, 3], runtime_min: 60, runtime_max: 180, score_min: 6.5, language: ['en'], rating: ['PG-13'], studio: 420, from: '2020-01-01', providers: [8], watch_region: 'GB'});
    assert.deepEqual(a.browseSearch({genres: '28,x', runtime_max: 401, score_min: 11, language: 'eng', rating: '<b>', from: '2020-13-01', status: [9], studio: 0, votes_min: -1, watch_region: 'gb'}), {});
  });

  await t.test('several languages and content ratings can be picked', () => {
    assert.deepEqual(a.browseSearch({language: ['en', 'es'], rating: 'PG,PG-13'}), {language: ['en', 'es'], rating: ['PG', 'PG-13']});
    assert.deepEqual(a.browseSearch({language: ['en', 'eng'], rating: ['PG', '<b>']}), {});
    assert.equal(a.discoverBrowsePath('movie', {language: ['en', 'es'], rating: ['PG', 'R']}, 1, 'US'),
      '/api/discover/browse/movie?language=en%2Ces&rating=PG%2CR&region=US&page=1');
  });

  await t.test('a page drops filters its type does not have, and a typed rating number', () => {
    assert.deepEqual(a.browseSearch({studio: 420, status: [0]}, 'tv'), {status: [0]});
    assert.deepEqual(a.browseSearch({studio: 420, status: [0]}, 'movie'), {studio: 420});
    assert.deepEqual(a.browseSearch({rating: 12}), {rating: ['12']});
    assert.deepEqual(a.browseSearch({rating: [12, 'PG']}), {rating: ['12', 'PG']});
  });

  await t.test('a To date before From drops only To', () => {
    assert.deepEqual(a.browseSearch({from: '2020-01-01', to: '0002-12-31'}), {from: '2020-01-01'});
  });

  await t.test('filters are sent in a stable order, with the region when needed', () => {
    assert.equal(a.discoverBrowsePath('movie', {providers: [8, 9], genres: [28], sort: 'rating-desc'}, 2, 'GB'),
      '/api/discover/browse/movie?sort=rating-desc&genres=28&providers=8%2C9&region=GB&page=2');
    assert.equal(a.discoverBrowsePath('movie', {providers: [8], watch_region: 'CA'}, 1, 'GB'),
      '/api/discover/browse/movie?providers=8&watch_region=CA&region=GB&page=1');
    assert.equal(a.discoverBrowsePath('movie', {watch_region: 'CA'}, 1, 'GB'), '/api/discover/browse/movie?page=1');
    assert.equal(a.discoverBrowsePath('tv', {runtime_max: 60, from: '2010-01-01'}, 1, 'GB'), '/api/discover/browse/tv?from=2010-01-01&runtime_max=60&page=1');
  });

  await t.test('hidden genres are kept and sent', () => {
    assert.deepEqual(a.browseSearch({exclude_genres: '27,53'}), {exclude_genres: [27, 53]});
    assert.equal(a.discoverBrowsePath('movie', {genres: [28], exclude_genres: [27, 53]}, 1), '/api/discover/browse/movie?genres=28&exclude_genres=27%2C53&page=1');
  });

  await t.test('Out now and Upcoming are kept as words and sent as dates', () => {
    assert.deepEqual(a.browseSearch({release: 'out', from: '2010-01-01'}), {release: 'out', from: '2010-01-01'});
    assert.deepEqual(a.browseSearch({release: 'soon'}), {});
    assert.deepEqual(a.browseSearch({release: 'upcoming', to: '1999-12-31'}), {to: '1999-12-31'}, 'nothing is upcoming until a day now past');
    const sent = a.discoverBrowsePath('movie', {release: 'out'}, 1);
    assert.match(sent, /\?to=\d{4}-\d{2}-\d{2}&page=1$/);
    assert.match(a.discoverBrowsePath('movie', {release: 'upcoming'}, 1), /\?from=\d{4}-\d{2}-\d{2}&page=1$/);
  });

  await t.test('every pick counts; a range counts once', () => {
    assert.equal(a.countActiveFilters({runtime_min: 60, runtime_max: 120, genres: [28, 12], sort: 'rating-asc'}), 3);
    assert.equal(a.countActiveFilters({from: '2020-01-01', to: '2021-01-01', rating: ['G', 'R'], language: ['en', 'es'], providers: [8, 9], watch_region: 'CA', keywords: [1], exclude_keywords: [2]}), 9);
    assert.equal(a.countActiveFilters({release: 'out', from: '2020-01-01', genres: [28], exclude_genres: [27]}), 4);
    assert.equal(a.countActiveFilters({genres: [28, 10751], from: '2010-01-01', to: '2019-12-31'}), 3);
    assert.equal(a.countActiveFilters({watch_region: 'CA'}), 0);
    assert.equal(a.countActiveFilters({}), 0);
  });

  await t.test('shows are called TV shows', () => {
    assert.ok(a.DISCOVER_LISTS.some((l) => l.title === 'Popular TV shows'));
    assert.equal(a.discoverListTitle('upcoming'), 'Upcoming movies');
    assert.equal(a.discoverListTitle('everything'), null);
  });
});
