import assert from 'node:assert/strict';
import test from 'node:test';
import {readdirSync, readFileSync, statSync} from 'node:fs';
import {join} from 'node:path';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/arrApps';");
const radarr = (extra = {}) => ({id: 3, kind: 'radarr', name: 'Movies', url: 'http://radarr.lan:7878', key_set: true, is_default: true, enabled: true, quality_profile_id: 4, metadata_profile_id: 0, root_folder: '/media/movies', tags: [2], minimum_availability: 'released', series_type: null, season_folders: null, search_on_add: true, is_4k: false, tag_requests: false, request_deletion: 'mum', link_url: '', version: '5.14.0', revision: 2, ...extra});
const lidarr = (extra = {}) => radarr({kind: 'lidarr', name: 'Music', url: 'http://lidarr.lan:8686', is_default: false, quality_profile_id: 0, root_folder: '', tags: [], minimum_availability: null, version: '3.1.0', ...extra});
const sonarr = (extra = {}) => ({...radarr({kind: 'sonarr', name: 'Series', minimum_availability: null, series_type: 'standard', season_folders: true}), ...extra});

test('Radarr and Sonarr app adapters', async t => {
  const a = await load();

  await t.test('app records are strict and never carry a key', () => {
    assert.deepEqual(a.parseArrApp({...radarr(), api_key: 'secret'}), radarr());
    assert.equal(a.parseArrApp(sonarr()).series_type, 'standard');
    for (const bad of [radarr({kind: 'lidarr'}), radarr({kind: 'readarr'}), lidarr({is_default: true}), lidarr({quality_profile_id: 4}), lidarr({root_folder: '/m'}), lidarr({quality_profile_id: 4, root_folder: '/m'}), radarr({metadata_profile_id: 5}), radarr({key_set: false}), radarr({series_type: 'standard'}), sonarr({season_folders: null}), radarr({tags: [2, 0]}), radarr({minimum_availability: 'tba'}), radarr({version: ''}), radarr({is_4k: 'yes'}), radarr({tag_requests: undefined}), radarr({link_url: null})])
      assert.throws(() => a.parseArrApp(bad));
    assert.deepEqual(a.parseArrApp(lidarr()), lidarr());
    const ready = lidarr({is_default: true, quality_profile_id: 3, metadata_profile_id: 5, root_folder: '/music'});
    assert.deepEqual(a.parseArrApp(ready), ready);
    assert.deepEqual([a.hasRequestSettings(lidarr()), a.hasRequestSettings(ready)], [false, true]);
    assert.throws(() => a.parseArrApps({apps: [radarr(), radarr()]}));
    assert.equal(a.parseArrApps({apps: [radarr(), sonarr({id: 4})]}).length, 2);
  });

  await t.test('test results are strict', () => {
    const ok = {version: '5.14.0', quality_profiles: [{id: 4, name: 'HD'}], metadata_profiles: [], root_folders: [{path: '/m', free_space: 10}], tags: []};
    assert.deepEqual(a.parseArrInspection({...ok, extra: 1}), ok);
    for (const bad of [{...ok, quality_profiles: [{id: 0, name: 'x'}]}, {...ok, root_folders: [{path: '', free_space: 1}]}, {...ok, version: ''}, {...ok, metadata_profiles: undefined}, {...ok, tags: null}])
      assert.throws(() => a.parseArrInspection(bad));
  });

  await t.test('a stored key is reused only at the stored address', () => {
    const server = a.parseArrApp(radarr());
    const values = a.arrValuesFromApp(server);
    assert.equal(a.arrKeyNeeded(values, server), false);
    assert.equal(a.arrKeyNeeded({...values, url: 'http://radarr.lan:7878/'}, server), false);
    assert.equal(a.arrKeyNeeded({...values, url: 'http://elsewhere:7878'}, server), true);
    assert.equal(a.arrKeyNeeded({...values, url: 'http://elsewhere:7878', api_key: 'new'}, server), false);
    assert.equal(a.arrKeyNeeded(a.emptyArrValues(true)), true);
    assert.throws(() => a.arrAppPayload('radarr', {...values, url: 'http://elsewhere:7878'}, server));
  });

  await t.test('request deletion defaults to MUM only and survives connection edits', () => {
    assert.equal(a.emptyArrValues(true).request_deletion, 'mum');
    for (const request_deletion of ['mum', 'both', 'ask']) {
      const app = a.parseArrApp(sonarr({request_deletion}));
      const changed = a.withArrConnection(app, {...a.arrConnectionOf(app), name: 'Shows'});
      assert.equal(a.arrAppPayload('sonarr', changed, app).request_deletion, request_deletion);
    }
    assert.throws(() => a.parseArrApp(radarr({request_deletion: 'unknown'})));
  });

  await t.test('payloads carry only their own app fields', () => {
    const values = {...a.emptyArrValues(true), name: ' Movies ', url: 'http://radarr.lan:7878//', api_key: 'k', quality_profile_id: 4, root_folder: '/m', tags: [2]};
    const movie = a.arrAppPayload('radarr', values);
    assert.deepEqual(movie, {kind: 'radarr', name: 'Movies', url: 'http://radarr.lan:7878', api_key: 'k', is_default: true, enabled: true, quality_profile_id: 4, metadata_profile_id: 0, root_folder: '/m', tags: [2], minimum_availability: 'released', series_type: null, season_folders: null, search_on_add: true, is_4k: false, tag_requests: false, request_deletion: 'mum', link_url: ''});
    const uhd = a.arrAppPayload('radarr', {...values, is_4k: true, tag_requests: true, link_url: ' https://radarr.example.com/ '});
    assert.deepEqual([uhd.is_4k, uhd.tag_requests, uhd.link_url], [true, true, 'https://radarr.example.com']);
    const series = a.arrAppPayload('sonarr', values, a.parseArrApp(sonarr({url: 'http://radarr.lan:7878'})));
    assert.equal(series.revision, 2);
    assert.equal(series.minimum_availability, null);
    assert.equal(series.series_type, 'standard');
    assert.equal(series.season_folders, true);
    assert.throws(() => a.arrAppPayload('radarr', {...values, quality_profile_id: null}));
  });
});

test('Lidarr takes requests once its profiles and root folder are chosen', async () => {
  const a = await load();
  const offers = {version: '3.1.0', quality_profiles: [{id: 3, name: 'Lossless'}], metadata_profiles: [{id: 5, name: 'Standard'}], root_folders: [{path: '/music', free_space: 1}], tags: []};
  const form = {name: 'Lidarr', url: 'http://l', api_key: 'k'};
  const ready = a.arrAppPayload('lidarr', a.newArrAppValues('lidarr', form, offers, true));
  assert.deepEqual([ready.is_default, ready.quality_profile_id, ready.metadata_profile_id, ready.root_folder], [true, 3, 5, '/music']);
  assert.throws(() => a.arrAppPayload('lidarr', {...a.newArrAppValues('lidarr', form, offers, true), metadata_profile_id: null}));
  // One that offers none can still be added, and takes no requests yet.
  const values = a.newArrAppValues('lidarr', form, {...offers, root_folders: []}, true);
  assert.deepEqual(a.arrAppPayload('lidarr', values), {kind: 'lidarr', name: 'Lidarr', url: 'http://l', api_key: 'k', is_default: false, enabled: true, quality_profile_id: 0, metadata_profile_id: 0, root_folder: '', tags: [], minimum_availability: null, series_type: null, season_folders: null, search_on_add: true, is_4k: false, tag_requests: false, request_deletion: 'mum', link_url: ''});
  const app = a.parseArrApp(lidarr());
  const renamed = a.arrAppPayload('lidarr', a.withArrConnection(app, {...a.arrConnectionOf(app), name: 'Albums'}), app);
  assert.deepEqual([renamed.name, renamed.quality_profile_id, renamed.root_folder, renamed.revision], ['Albums', 0, '', 2]);
  assert.deepEqual(['movie', 'tv', 'album'].map(a.arrKindFor), ['radarr', 'sonarr', 'lidarr']);
  assert.equal(a.arrRequestSettingsSummary(lidarr({quality_profile_id: 3, metadata_profile_id: 5, root_folder: '/music'})), '/music · Searches when added');
});

test('Takes requests and the request settings summary', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await loadFrontend("export * from './src/lib/arrApps';export {setAccessToken} from './src/store/authStore';");
  a.setAccessToken('session');
  const sent = [];
  globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, await r.json()]); return Response.json({data: {app: radarr({is_default: false, revision: 3})}}); };
  const saved = await a.setArrTakesRequests(radarr(), false);
  assert.deepEqual(sent, [['PUT', '/api/arr-apps/3/requests', {revision: 2, takes_requests: false}]]);
  assert.equal(saved.is_default, false);
  globalThis.fetch = async () => Response.json({data: {app: radarr({id: 9})}});
  await assert.rejects(a.setArrTakesRequests(radarr(), true));

  assert.equal(a.arrRequestSettingsSummary(radarr()), '/media/movies · Released · Searches when added');
  assert.equal(a.arrRequestSettingsSummary(sonarr({search_on_add: false, series_type: 'anime', root_folder: '/tv'})), '/tv · Anime · Season folders · Doesn’t search when added');
  assert.equal(a.arrRequestSettingsSummary(sonarr({season_folders: false})), '/media/movies · Standard · Searches when added');
});

test('the frontend uses the Arr app names the API uses', () => {
  const walk = (dir) => readdirSync(dir).flatMap((name) => statSync(join(dir, name)).isDirectory() ? walk(join(dir, name)) : [join(dir, name)]);
  for (const file of walk('frontend/src').filter((f) => /\.(ts|tsx)$/.test(f))) {
    const text = readFileSync(file, 'utf8');
    assert.doesNotMatch(text, /arr-servers|ArrServer|arrServer/, file);
  }
});
