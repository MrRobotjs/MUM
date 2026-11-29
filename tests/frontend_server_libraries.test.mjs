import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// A server's Libraries page reads each library with its activity on that
// server, for the chosen records.
const load = () => loadFrontend("export * from './src/lib/serverLibraries';export {setAccessToken} from './src/store/authStore';");

const library = (extra = {}) => ({id: 5, external_id: '1', name: 'Movies', library_type: 'movie', item_count: 120, parent_count: null, child_count: null, last_scanned: '2026-11-01T00:00:00Z', server_scanned_at: '2026-10-30T00:00:00Z', reads: 11, last_read_on: '2025-08-08', catalogue_synced: true,
  plays: 7, watch_seconds: 3600, last_streamed_at: '2026-11-02T00:00:00Z', sync_supported: true, sync_children: null,
  last_played: {title: 'Arrival', parent_title: null, media_type: 'movie', source: 'mum', poster_url: '/api/activity/history-images/3?s=a&e=1&g=b', link: {library_id: 5, media_id: 9, episode_id: null}}, ...extra});
const page = (extra = {}) => ({server_id: 2, server_name: 'Plex++', service_type: 'plex', live: true, records: 'all', items: [library()], episodes_and_tracks_supported: true, ...extra});

test('server libraries adapter', async t => {
  const before = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = before.fetch; globalThis.window = before.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const m = await load();
  m.setAccessToken('session');

  await t.test('reads the libraries for the chosen records', async () => {
    let seen;
    globalThis.fetch = async req => { seen = new URL(req.url); return Response.json({data: page()}); };
    const result = await m.fetchServerLibraries(2, 'all');
    assert.equal(seen.pathname, '/api/servers/2/library-activity');
    assert.deepEqual(Object.fromEntries(seen.searchParams), {records: 'all'});
    assert.equal(result.items[0].name, 'Movies');
    assert.equal(result.items[0].last_played.link.media_id, 9);
    assert.equal(result.items[0].watch_seconds, 3600);
    assert.equal(result.items[0].parent_count, null);
    assert.equal(result.episodes_and_tracks_supported, true);
    assert.equal(result.items[0].sync_supported, true);
    assert.equal(result.items[0].sync_children, null);
    assert.equal(result.items[0].server_scanned_at, '2026-10-30T00:00:00Z');
    assert.deepEqual([result.items[0].reads, result.items[0].last_read_on], [11, '2025-08-08']);
  });

  await t.test('accepts libraries without plays or a known type', async () => {
    globalThis.fetch = async () => Response.json({data: page({records: 'server', items: [library({library_type: null, item_count: null, parent_count: 12, child_count: 693, last_scanned: null, plays: 0, watch_seconds: null, last_streamed_at: null, last_played: null})]})});
    const result = await m.fetchServerLibraries(2, 'server');
    assert.equal(result.items[0].last_played, null);
    assert.equal(result.items[0].child_count, 693);
    assert.equal(result.items[0].item_count, null);
    assert.equal(result.items[0].library_type, null);
  });

  await t.test('refuses bad requests before sending and unexpected replies', async () => {
    let called = false;
    globalThis.fetch = async () => { called = true; return Response.json({}); };
    await assert.rejects(m.fetchServerLibraries(0, 'all'));
    await assert.rejects(m.fetchServerLibraries(2, 'both'));
    assert.equal(called, false);
    for (const bad of [page({server_id: 3}), page({records: 'mum'}), page({items: [library(), library()]}), page({items: [library({plays: -1})]}),
      page({items: [library({name: 7})]}), page({items: [library({child_count: -2})]}), page({episodes_and_tracks_supported: undefined}), page({episodes_and_tracks_supported: 'yes'}), page({items: [library({parent_count: '3'})]}), page({items: [library({sync_supported: undefined})]}), page({items: [library({server_scanned_at: 5})]}), page({items: [library({reads: -1})]}), page({items: [library({last_read_on: '2025-08-08T00:00:00Z'})]}), page({items: [library({sync_children: 'seasons'})]}), page({items: [library({last_played: {title: 'x', source: 'other', media_type: '', parent_title: null}})]})]) {
      globalThis.fetch = async () => Response.json({data: bad});
      await assert.rejects(m.fetchServerLibraries(2, 'all'), /Invalid/);
    }
  });

  await t.test('starts a sync of every library, with or without episodes and tracks', async () => {
    const sent = [];
    globalThis.fetch = async req => { sent.push({url: new URL(req.url).pathname, method: req.method, body: await req.json()}); return Response.json({data: {server_id: 2, include_episodes_and_tracks: true}}, {status: 202}); };
    await m.startLibrariesRefresh(2, true);
    globalThis.fetch = async req => { sent.push({url: new URL(req.url).pathname, method: req.method, body: await req.json()}); return Response.json({data: {server_id: 2, include_episodes_and_tracks: false}}, {status: 202}); };
    await m.startLibrariesRefresh(2, false);
    assert.deepEqual(sent, [
      {url: '/api/servers/2/refresh-libraries', method: 'POST', body: {include_episodes_and_tracks: true}},
      {url: '/api/servers/2/refresh-libraries', method: 'POST', body: {include_episodes_and_tracks: false}},
    ]);
    globalThis.fetch = async () => Response.json({data: {server_id: 3, include_episodes_and_tracks: true}}, {status: 202});
    await assert.rejects(m.startLibrariesRefresh(2, true), /could not be confirmed/);
    await assert.rejects(m.startLibrariesRefresh(0, true));
  });

  await t.test('starts a sync of one library in the background', async () => {
    let sent;
    globalThis.fetch = async req => { sent = {url: new URL(req.url).pathname, method: req.method, body: await req.json()}; return Response.json({data: {library_id: 5, include_episodes_and_tracks: true}}, {status: 202}); };
    await m.startLibraryRefresh(5, true);
    assert.deepEqual(sent, {url: '/api/libraries/5/refresh', method: 'POST', body: {include_episodes_and_tracks: true}});
    globalThis.fetch = async () => Response.json({data: {library_id: 6, include_episodes_and_tracks: true}}, {status: 202});
    await assert.rejects(m.startLibraryRefresh(5, true), /could not be confirmed/);
    await assert.rejects(m.startLibraryRefresh(0, false));
  });
});
