import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const sections = (extra = {}) => ({watching_now: false, recently_watched: true, most_watched: true, requests: false, joined: true, ...extra});
const profile = (extra = {}) => ({user_uuid: 'u-1', mine: false, name: 'Robin', about: 'Slow films.', joined: '2025-03', sharing: null, watching_now: null,
  recently_watched: [{media_type: 'episode', title: 'A Show', subtitle: 'Pilot', days_ago: 1, private: false, poster_url: '/api/profiles/u-1/posters/recorded/9?s=x'}],
  most_watched: [{media_type: 'movie', title: 'A film', count: 2, counted: 'plays', private: false, poster_url: null}], requests: null, ...extra});
const request = (extra = {}) => ({media_type: 'movie', tmdb_id: 603, album_id: null, artist: null, title: 'Asked for', year: 1999, seasons: [], status: 'pending', download_stage: null, days_ago: 0, poster_url: null, ...extra});

test('Profiles', async t => {
  const a = await loadFrontend("export * from './src/lib/profiles';");

  await t.test('answers are checked and only known fields are kept', () => {
    const parsed = a.parseProfile(profile({username: 'secret', requests: [request({decline_reason: 'no'})]}));
    assert.equal('username' in parsed, false);
    assert.equal('decline_reason' in parsed.requests[0], false);
    assert.equal(parsed.watching_now, null);
    for (const bad of [{joined: '2025-03-14'}, {name: null}, {sharing: {visible_to: 'public', sections: sections()}}, {sharing: {visible_to: 'me', sections: {}}}, {recently_watched: {}},
      {recently_watched: [{...profile().recently_watched[0], poster_url: 'https://elsewhere.test/a.jpg'}]}, {most_watched: [{...profile().most_watched[0], counted: 'hours'}]}, {requests: [request({status: 'declined'})]}])
      assert.throws(() => a.parseProfile(profile(bad)), undefined, JSON.stringify(bad));
  });

  await t.test('days are never closer than a day', () => {
    assert.deepEqual([0, 1, 2, 6, 7, 13, 14, 59, 60, 364, 365].map(a.daysAgoText),
      ['Today', 'Yesterday', '2 days ago', '6 days ago', 'Last week', 'Last week', '2 weeks ago', '8 weeks ago', '2 months ago', '12 months ago', 'Over a year ago']);
    assert.equal(a.joinedText('2025-03'), 'March 2025');
  });

  await t.test('counts say what was counted', () => {
    const say = (count, counted, media_type) => a.describeMostWatched({count, counted, media_type});
    assert.deepEqual([say(31, 'episodes', 'episode'), say(1, 'episodes', 'Episode'), say(1, 'plays', 'Movie'), say(2, 'plays', 'movie'), say(4, 'plays', 'track')],
      ['31 episodes', '1 episode', 'Watched once', 'Watched twice', 'Played 4 times']);
  });

  await t.test('saving sends every choice and the libraries that are private', async t => {
    t.after(() => { delete globalThis.profileSaves; });
    globalThis.profileSaves = [];
    const m = await loadFrontend("export {saveProfileSettings} from './src/lib/profiles';", {mock: {filter: /util\/apiClient$/,
      module: () => 'export class ApiError extends Error {} export const requestJson=async(url,init)=>{globalThis.profileSaves.push([url,init.method,JSON.parse(init.body)]);return {data:globalThis.profileSaved};};'}});
    const settings = {revision: 3, name: 'Robin', about: '', visible_to: 'everyone', sections: sections(), libraries: [{id: 1, name: 'Films', server_name: 'Home', service_type: 'plex', private: true}, {id: 2, name: 'Shows', server_name: 'Home', service_type: 'plex', private: false}]};
    globalThis.profileSaved = {...settings, revision: 4};
    t.after(() => { delete globalThis.profileSaved; });
    assert.equal((await m.saveProfileSettings(settings)).revision, 4);
    assert.deepEqual(globalThis.profileSaves, [['/api/account/profile-settings', 'PUT', {revision: 3, name: 'Robin', about: '', visible_to: 'everyone', sections: sections(), private_libraries: [1]}]]);
  });
});

test('the profile page', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.profileAnswer; delete globalThis.profilesOn; });
  const m = await loadFrontend(`
import React from 'react'; import {renderToString} from 'react-dom/server';
import {ProfilePage} from './src/pages/ProfilePage'; import {ApiError} from './src/util/apiClient';
export {ApiError}; export const render=()=>renderToString(React.createElement(ProfilePage));`, {mock: {
    filter: s => s === '@tanstack/react-router' || /hooks\/useProfile$|hooks\/useAccountDisplay$|contexts\/AuthContext$/.test(s),
    module: s => s === '@tanstack/react-router' ? `import React from 'react'; export const useParams=()=>({userUuid:'u-1'}),Navigate=()=>null,useNavigate=()=>()=>{},useLocation=()=>({pathname:'/profile'}); export const Link=({children,to,search,className})=>React.createElement('a',{href:to+(search?.tab?'?tab='+search.tab:''),className},children);`
      : /AuthContext$/.test(s) ? 'export const useAuth=()=>({user:null});' : /useProfile$/.test(s) ? 'export const useProfilesFeature=()=>globalThis.profilesOn; export const useProfile=()=>globalThis.profileAnswer;'
        : "export const useAccountDisplay=()=>({formatRelative:x=>x,formatTimestamp:x=>x});",
  }});
  const show = (data, error) => { globalThis.profileAnswer = {data, error, mutate() {}}; return m.render().replaceAll('<!-- -->', ''); };
  globalThis.profilesOn = true;

  const other = show(profile());
  assert.match(other, /Robin/); assert.match(other, /Here since March 2025/); assert.match(other, /Recently watched/); assert.match(other, /Yesterday/);
  assert.doesNotMatch(other, /See as others|Only you|Everyone here|tab=privacy/);
  assert.match(show(profile({recently_watched: null, most_watched: []})), /Robin hasn’t shared anything else/);

  const own = show(profile({mine: true, about: '', sharing: {visible_to: 'me', sections: sections()}, recently_watched: [{...profile().recently_watched[0], private: true}], requests: [request()]}));
  assert.match(own, /See as others/); assert.match(own, /Only you can see your profile/); assert.match(own, /Only you see this/); assert.match(own, /You haven’t written anything/); assert.match(own, /Requested today/);
  assert.doesNotMatch(own, /Everyone here/);
  assert.match(show(profile({mine: true, sharing: {visible_to: 'everyone', sections: sections()}})), /Everyone here/);

  // Closed since it was read: what was shown before goes away.
  const closed = show(profile(), new m.ApiError('gone', 404));
  assert.match(closed, /This profile isn’t available/); assert.doesNotMatch(closed, /Robin/);
  assert.match(show(profile(), new m.ApiError('later', 500)), /Robin/);
  globalThis.profilesOn = false;
  assert.match(show(profile()), /This profile isn’t available/);
});
