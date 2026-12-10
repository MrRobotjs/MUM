import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/arrServers';");
const radarr = (extra = {}) => ({id: 3, kind: 'radarr', name: 'Movies', url: 'http://radarr.lan:7878', key_set: true, is_default: true, enabled: true, quality_profile_id: 4, root_folder: '/media/movies', tags: [2], minimum_availability: 'released', series_type: null, season_folders: null, search_on_add: true, is_4k: false, tag_requests: false, link_url: '', version: '5.14.0', revision: 2, ...extra});
const sonarr = (extra = {}) => ({...radarr({kind: 'sonarr', name: 'Series', minimum_availability: null, series_type: 'standard', season_folders: true}), ...extra});

test('Radarr and Sonarr server adapters', async t => {
  const a = await load();

  await t.test('server records are strict and never carry a key', () => {
    assert.deepEqual(a.parseArrServer({...radarr(), api_key: 'secret'}), radarr());
    assert.equal(a.parseArrServer(sonarr()).series_type, 'standard');
    for (const bad of [radarr({kind: 'lidarr'}), radarr({key_set: false}), radarr({series_type: 'standard'}), sonarr({season_folders: null}), radarr({tags: [2, 0]}), radarr({minimum_availability: 'tba'}), radarr({version: ''}), radarr({is_4k: 'yes'}), radarr({tag_requests: undefined}), radarr({link_url: null})])
      assert.throws(() => a.parseArrServer(bad));
    assert.throws(() => a.parseArrServers({servers: [radarr(), radarr()]}));
    assert.equal(a.parseArrServers({servers: [radarr(), sonarr({id: 4})]}).length, 2);
  });

  await t.test('test results are strict', () => {
    const ok = {version: '5.14.0', quality_profiles: [{id: 4, name: 'HD'}], root_folders: [{path: '/m', free_space: 10}], tags: []};
    assert.deepEqual(a.parseArrInspection({...ok, extra: 1}), ok);
    for (const bad of [{...ok, quality_profiles: [{id: 0, name: 'x'}]}, {...ok, root_folders: [{path: '', free_space: 1}]}, {...ok, version: ''}, {...ok, tags: null}])
      assert.throws(() => a.parseArrInspection(bad));
  });

  await t.test('a stored key is reused only at the stored address', () => {
    const server = a.parseArrServer(radarr());
    const values = a.arrValuesFromServer(server);
    assert.equal(a.arrKeyNeeded(values, server), false);
    assert.equal(a.arrKeyNeeded({...values, url: 'http://radarr.lan:7878/'}, server), false);
    assert.equal(a.arrKeyNeeded({...values, url: 'http://elsewhere:7878'}, server), true);
    assert.equal(a.arrKeyNeeded({...values, url: 'http://elsewhere:7878', api_key: 'new'}, server), false);
    assert.equal(a.arrKeyNeeded(a.emptyArrValues(true)), true);
    assert.throws(() => a.arrServerPayload('radarr', {...values, url: 'http://elsewhere:7878'}, server));
  });

  await t.test('payloads carry only their own app fields', () => {
    const values = {...a.emptyArrValues(true), name: ' Movies ', url: 'http://radarr.lan:7878//', api_key: 'k', quality_profile_id: 4, root_folder: '/m', tags: [2]};
    const movie = a.arrServerPayload('radarr', values);
    assert.deepEqual(movie, {kind: 'radarr', name: 'Movies', url: 'http://radarr.lan:7878', api_key: 'k', is_default: true, enabled: true, quality_profile_id: 4, root_folder: '/m', tags: [2], minimum_availability: 'released', series_type: null, season_folders: null, search_on_add: true, is_4k: false, tag_requests: false, link_url: ''});
    const uhd = a.arrServerPayload('radarr', {...values, is_4k: true, tag_requests: true, link_url: ' https://radarr.example.com/ '});
    assert.deepEqual([uhd.is_4k, uhd.tag_requests, uhd.link_url], [true, true, 'https://radarr.example.com']);
    const series = a.arrServerPayload('sonarr', values, a.parseArrServer(sonarr({url: 'http://radarr.lan:7878'})));
    assert.equal(series.revision, 2);
    assert.equal(series.minimum_availability, null);
    assert.equal(series.series_type, 'standard');
    assert.equal(series.season_folders, true);
    assert.throws(() => a.arrServerPayload('radarr', {...values, quality_profile_id: null}));
  });
});

test('the server dialog keeps its choices locked until a test succeeds', async () => {
  const {readFile} = await import('node:fs/promises');
  const dialog = await readFile(new URL('../frontend/src/components/discover/ArrServerDialog.tsx', import.meta.url), 'utf8');
  // The choices are always shown, but only usable after Test connection.
  assert.doesNotMatch(dialog, /\{inspection \? \(\s*<div className="space-y-4 rounded-lg/);
  assert.match(dialog, /aria-label="Quality profile"/);
  assert.equal((dialog.match(/disabled=\{!inspection\}/g) ?? []).length >= 2, true);
  assert.match(dialog, /Test the connection first/);
  assert.match(dialog, /label="Tag requests"/);
  assert.match(dialog, /label="4K server"/);
  assert.match(dialog, /Link address \(optional\)/);
});
