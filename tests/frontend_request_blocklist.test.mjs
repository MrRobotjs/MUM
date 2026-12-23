import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/requestBlocklist';");

const entry = (extra = {}) => ({media_type: 'movie', tmdb_id: 603, album_id: null, artist: null, tvdb_id: null, title: 'The Matrix', year: 1999, poster_url: null, reason: 'Not here',
  blocked_by: 'admin', created_at: '2026-12-10T10:00:00.000000000Z', updated_at: '2026-12-10T10:00:00.000000000Z', ...extra});

const ALBUM = '0da340a0-6ad7-4fc2-a272-6f94393a7831';
const albumEntry = (extra = {}) => entry({media_type: 'album', tmdb_id: null, album_id: ALBUM, artist: 'Frank Ocean', title: 'Blonde', year: 2016, ...extra});

test('Request blocklist adapters', async t => {
  const a = await load();

  await t.test('blocked titles are strict and copy only known fields', () => {
    assert.deepEqual(a.parseBlocklist({titles: [{...entry(), secret: 1}]}), [entry()]);
    assert.deepEqual(a.parseBlocklist({titles: [entry({reason: null, blocked_by: null, year: null})]})[0].reason, null);
    for (const bad of [entry({media_type: 'book'}), entry({tmdb_id: 0}), entry({title: ''}), entry({reason: 'x'.repeat(201)}), entry({poster_url: 'https://elsewhere/x.jpg'}),
      entry({tvdb_id: 5}), entry({created_at: ''})])
      assert.throws(() => a.parseBlocklist({titles: [bad]}), JSON.stringify(bad));
    assert.throws(() => a.parseBlocklist({titles: null}));
  });

  await t.test('albums are named by their MusicBrainz ID', () => {
    assert.deepEqual(a.parseBlocklist({titles: [albumEntry()]}), [albumEntry()]);
    for (const bad of [albumEntry({album_id: '603'}), albumEntry({tmdb_id: 603}), albumEntry({tvdb_id: 5}), entry({album_id: ALBUM})])
      assert.throws(() => a.parseBlocklist({titles: [bad]}), JSON.stringify(bad));
    assert.equal(a.unblockPath(albumEntry()), `/api/admin-requests/blocklist/album/${ALBUM}`);
  });

  await t.test('reasons are checked before sending', () => {
    assert.equal(a.blockReasonProblem(''), null);
    assert.equal(a.blockReasonProblem('x'.repeat(200)), null);
    assert.equal(a.blockReasonProblem('x'.repeat(201)), 'Keep the reason to 200 characters.');
    assert.equal(a.unblockPath({media_type: 'tv', tmdb_id: 1399}), '/api/admin-requests/blocklist/tv/1399');
  });
});
