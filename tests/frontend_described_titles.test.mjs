import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

test('Titles described in words', async t => {
  const a = await loadFrontend("export * from './src/lib/describedTitles';export {browseSearch, filteredSearchPath, searchableFilters, withoutSearchableFilters, countActiveFilters, discoverBrowsePath} from './src/lib/discover';");
  const filters = (text, type = 'movie') => a.describeTitles(text, type)?.filters ?? null;

  await t.test('a description becomes filters', () => {
    assert.deepEqual(a.describeTitles('80s horror rated 7+ no anime', 'movie'), {filters: {from: '1980-01-01', to: '1989-12-31', genres: [27], score_min: 7, anime: 'hide'}, parts: ['1980s', 'Horror', 'score 7+', 'no Anime']});
    assert.deepEqual(filters('Romantic comedies'), {genres: [10749, 35], genre_match: 'all'});
    assert.deepEqual(filters('korean thrillers since 2015'), {language: ['ko'], genres: [53], from: '2015-01-01'});
    assert.deepEqual(filters('sci-fi movies from the 90’s'), {genres: [878], from: '1990-01-01', to: '1999-12-31'});
    assert.deepEqual(filters('action movies without horror or anime'), {genres: [28], exclude_genres: [27], anime: 'hide'});
    assert.deepEqual(filters('comedies under 2 hours'), {genres: [35], runtime_max: 120});
    assert.deepEqual(filters('drama between 1990 and 1995'), {genres: [18], from: '1990-01-01', to: '1995-12-31'});
    assert.deepEqual(filters('anime shows', 'tv'), {anime: 'only'});
    assert.deepEqual(filters('kids shows from the 2010s', 'tv'), {genres: [10762], from: '2010-01-01', to: '2019-12-31'});
    assert.deepEqual(a.describeTitles('action or family movies', 'movie'), {filters: {genres: [28, 10751]}, parts: ['Action or Family']});
    assert.deepEqual(filters('romance or comedy'), {genres: [10749, 35]});
    assert.deepEqual(filters('horror 8.5+'), {genres: [27], score_min: 8.5});
  });

  await t.test('titles stay titles', () => {
    for (const title of ['Scary Movie', 'Family', 'Horror', '1917', '2012', 'War Horse', 'American Horror Story', 'Blade Runner 2049', 'Wonder Woman 1984', 'About Time', 'What About Bob', 'Kids', 'No Country for Old Men',
      'The Fantastic Four', 'Drama Queen', 'French Exit', 'Crime 101', 'Batman', 'Date Movie', 'constructor', 'anime', 'The Japanese Wife', ''])
      assert.equal(a.describeTitles(title, 'movie'), null, title);
    for (const title of ["That '70s Show", 'The Fall and Rise of the 90s girl', 'The Office', 'Reality', 'American Crime Story']) assert.equal(a.describeTitles(title, 'tv'), null, title);
  });

  await t.test('a title can come before plain phrases', () => {
    assert.deepEqual(a.describeTitles('The Batman from the 90s', 'movie'), {filters: {from: '1990-01-01', to: '1999-12-31'}, parts: ['1990s'], name: 'the batman'});
    assert.deepEqual(a.describeTitles('batman movies no animation rated 7', 'movie'), {filters: {exclude_genres: [16], score_min: 7}, parts: ['no Animation', 'score 7+'], name: 'batman'});
  });

  await t.test('what titles are about is looked up as a keyword', () => {
    assert.deepEqual(a.describeTitles('80s movies about time travel', 'movie'), {filters: {from: '1980-01-01', to: '1989-12-31'}, parts: ['1980s', 'about time travel'], topic: 'time travel'});
    assert.deepEqual(a.describeTitles('movies about vampires from the 90s', 'movie'), {filters: {from: '1990-01-01', to: '1999-12-31'}, parts: ['1990s', 'about vampires'], topic: 'vampires'});
    assert.equal(a.describeTitles('horror shows', 'tv').topic, 'horror', 'shows have no horror genre');
    const found = [{id: 1, name: 'vampire bat'}, {id: 2, name: 'Vampire'}];
    assert.deepEqual([a.topicKeyword('vampires', found), a.topicKeyword('bats', found), a.topicKeyword('bats', [])], [2, 1, null]);
  });

  await t.test('described filters join the picked ones and win over them', () => {
    assert.deepEqual(a.mergeFilters({genres: [28, 27], score_min: 5, to: '1950-01-01', release: 'out', sort: 'rating-desc'}, {genres: [35], exclude_genres: [27], from: '1980-01-01'}),
      {genres: [28, 35], genre_match: 'all', exclude_genres: [27], score_min: 5, from: '1980-01-01', sort: 'rating-desc'});
    assert.deepEqual(a.mergeFilters({}, {genres: [28, 35]}), {genres: [28, 35]});
    assert.deepEqual(a.mergeFilters({genres: [1, 2], genre_match: 'all'}, {score_min: 7}), {genres: [1, 2], genre_match: 'all', score_min: 7});
  });

  await t.test('a search sends only the filters it can use', () => {
    const picked = {q: 'love', sort: 'rating-desc', genres: [27, 53], anime: 'hide', providers: [8], runtime_max: 90, score_min: 7, from: '1980-01-01'};
    assert.equal(a.filteredSearchPath('love', 4, 'movie', picked), '/api/discover/search?query=love&page=4&type=movie&from=1980-01-01&genres=27%2C53&anime=hide&score_min=7&genre_match=any');
    assert.doesNotMatch(a.filteredSearchPath('love', 1, 'movie', {genres: [27, 53], genre_match: 'all'}) + a.filteredSearchPath('love', 1, 'movie', {genres: [27]}), /genre_match/);
    assert.deepEqual(a.withoutSearchableFilters(picked), {q: 'love', sort: 'rating-desc', providers: [8], runtime_max: 90});
    assert.equal(a.countActiveFilters(a.searchableFilters(picked)), 5);
    assert.match(a.filteredSearchPath('love', 1, 'tv', {release: 'out'}), /&to=\d{4}-\d\d-\d\d$/);
  });

  await t.test('one of the genres is enough unless all are asked for', () => {
    assert.equal(a.discoverBrowsePath('movie', {genres: [28, 10751]}, 1), '/api/discover/browse/movie?genres=28%2C10751&genre_match=any&page=1');
    assert.equal(a.discoverBrowsePath('movie', a.browseSearch({genres: [28, 10751], genre_match: 'all'}), 1), '/api/discover/browse/movie?genres=28%2C10751&page=1');
    assert.deepEqual(a.browseSearch({genre_match: 'some'}), {});
    assert.equal(a.countActiveFilters({genre_match: 'all'}), 0);
  });

  await t.test('anime and exact words are kept in the address', () => {
    assert.deepEqual(a.browseSearch({q: '80s horror', exact: true, anime: 'only'}), {q: '80s horror', exact: true, anime: 'only'});
    assert.deepEqual(a.browseSearch({exact: true, anime: 'yes'}), {});
    assert.equal(a.countActiveFilters({anime: 'only', genres: [28]}), 2);
    assert.equal(a.countActiveFilters({anime: 'hide', genres: [28]}), 2);
  });
});
