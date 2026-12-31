import test from 'node:test';
import assert from 'node:assert/strict';
import {loadFrontend} from './frontendLoader.mjs';
test('canonical return paths and guard precedence', async()=>{
 const m=await loadFrontend("export * from './src/router/routePaths'; export {resolvePath} from '@tanstack/react-router';");
 for(const p of ['/x/..//evil.test/a','/x/%2e%2e//evil.test/a','/x/..//admin/users','//evil.test','https://evil.test','/\\evil.test','/ok\\bad','/ok\nbad','/%5c%5cevil.test','/%0a','/%zz','/login','/login/','/%6cogin','/a/../login?x=1','/login%2f','/account?x=%0a','/account#%5c','/login#x','/login?x=1',null,42,'/'+'x'.repeat(2048)]) assert.equal(m.safeNextPath(p),null,String(p));
 for(const p of ['/x/..//evil.test/a','/x/%2e%2e//evil.test/a','/x/..//admin/users']) assert.equal(m.postLoginPath(p,[]),'/home');
 for(const p of ['/admin/../account?tab=profile#name','/account?next=https://example.test#ok','/home']) assert.equal(new URL(m.safeNextPath(p),'https://mum.invalid').origin,'https://mum.invalid');
 assert.equal(m.safeNextPath('/admin/../account?tab=profile#name'),'/account?tab=profile#name');
 assert.equal(m.safeNextPath('/account?next=https://example.test#ok'),'/account?next=https://example.test#ok');
 for(const p of ['/admin','/admin/users','/%61dmin/users','/x/../admin/users?x=1']) { assert.equal(m.isAdminPath(p),true,p);assert.equal(m.postLoginPath(p,[]),'/home'); }
 for(const p of ['/administrator','/home?next=/admin','/account#/admin']) assert.equal(m.isAdminPath(p),false);
 assert.equal(m.resolvePath('/', '/login/'),'/login');
 assert.equal(m.postLoginPath('/admin/users',['administrator','view_users']),'/admin/users');assert.equal(m.postLoginPath(undefined,['administrator','view_users']),'/home');
 const base={loading:false,unauthorized:false,failed:false,signedIn:true,allowed:false};
 for(const [state,require,want] of [[base,'signed-in','allow'],[base,'admin','home'],[{...base,allowed:true},'admin','allow'],[{...base,loading:true,unauthorized:true},'admin','loading'],[{...base,unauthorized:true,failed:true},'admin','login'],[{...base,failed:true,signedIn:false},'admin','error'],[{...base,failed:true},'admin','error'],[{...base,signedIn:false},'admin','login']])assert.equal(m.guardDecision(state,require),want);
});






test('each page behind Admin asks for the permission its content needs', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'");
  for (const [path, permission] of [['/admin/settings/people', 'view_users'], ['/admin/users', 'view_users'], ['/admin/users/', 'view_users'], ['/admin/users/11111111-1111-4111-8111-111111111111', 'view_users'], ['/admin/usersx', 'administrator'],
    ['/admin/settings/roles', 'view_roles'], ['/admin/settings/roles/everyone', 'view_roles'], ['/admin/settings/roles/mods/edit', 'view_roles'], ['/admin/settings/roles/new', 'create_roles'],
    ['/admin/invites', 'view_invites'], ['/admin/subscriptions', 'view_subscriptions'], ['/admin/subscriptions/plans/new', 'edit_plans'], ['/admin/subscriptions/plans/3', 'edit_plans'], ['/admin/settings/subscriptions', 'payment_settings'],
    ['/admin', 'administrator'], ['/admin/dashboard', 'view_logs'], ['/admin/settings/api-docs', 'administrator'], ['/admin/settings/later', 'administrator'],
    ['/admin/settings/cache', 'system_settings'], ['/admin/settings/info', 'system_settings'], ['/admin/settings/network', 'system_settings'],
    ['/admin/settings/general', 'general_settings'], ['/admin/settings/badges', 'general_settings'],
    ['/admin/settings/integrations/discord', 'integrations_destinations'], ['/admin/settings/integrations/discord/bot', 'discord_bot'], ['/admin/settings/destinations', 'integrations_destinations'],
    ['/admin/arr-apps', 'view_arr_apps'], ['/admin/arr-apps/movies/keep-searching', 'view_arr_apps'],
    ['/admin/streaming', 'view_streams'], ['/admin/history', 'view_history'], ['/admin/graphs', 'view_history'],
    ['/admin/servers', 'view_media_servers'], ['/admin/servers/plex/home', 'view_media_servers'], ['/admin/servers/plex/home/users', 'view_media_servers'], ['/admin/servers/plex/home/users/', 'view_media_servers'],
    ['/admin/servers/plex/home/users/jelly%20fan', 'view_users'], ['/admin/servers/plex/home/resources', 'view_media_servers'], ['/admin/servers/plex/home/uptime', 'view_media_servers'],
    ['/admin/servers/plex/home/history', 'view_history'], ['/admin/servers/plex/home/graphs', 'view_history'], ['/admin/servers/plex/home/libraries', 'view_libraries'],
    ['/admin/servers/plex/home/libraries/3/media/9', 'view_libraries'], ['/admin/servers/$serverType/$serverId/libraries/$libraryId', 'view_libraries'], ['/admin/servers/plex/history', 'view_media_servers'],
    ['/admin/settings/media-servers', 'view_media_servers'], ['/admin/settings/media-servers/plex', 'view_media_servers'], ['/admin/settings/media-servers/plex/servers/add', 'edit_media_servers'], ['/admin/settings/media-servers/plex/servers/home/edit', 'edit_media_servers']])
    assert.deepEqual(m.adminPagePermissions(path), [permission], path);
  // Jobs has the servers' refreshes and the Auto Languages checks: either opens it.
  assert.deepEqual(m.adminPagePermissions('/admin/settings/jobs'), ['edit_media_servers', 'auto_languages', 'system_settings']);
  // So do the other pages that hold more than one part.
  const opens = (path, ...held) => m.canOpenPage(path, p => held.includes(p));
  for (const [path, permissions] of [['/admin/settings/users/general', ['sign_in_settings', 'system_settings', 'general_settings']], ['/admin/settings/discover', ['discover_settings', 'edit_arr_apps']],
    ['/admin/settings/integrations', ['integrations_destinations', 'discord_bot', 'discover_settings']], ['/admin/settings/api-debug', ['view_logs', 'system_settings']],
    ['/admin/settings/arr-apps', ['edit_arr_apps', 'remove_arr_apps', 'keep_searching', 'stuck_downloads']], ['/admin/settings/arr-apps/movies', ['edit_arr_apps', 'remove_arr_apps', 'keep_searching', 'stuck_downloads']]])
    assert.deepEqual([...m.adminPagePermissions(path)], permissions, path);
  // The overview opens for whoever has something to set there.
  for (const held of ['general_settings', 'view_logs', 'keep_searching', 'payment_settings', 'remove_media_servers']) assert.equal(opens('/admin/settings', held), true, held);
  assert.equal(opens('/admin/settings', 'view_roles', 'view_media_servers', 'view_arr_apps'), false);
  assert.equal(m.canOpenPage('/admin/settings/jobs', p => p === 'auto_languages'), true);
  assert.equal(m.canOpenPage('/admin/settings/jobs', p => p === 'view_media_servers'), false);
  assert.equal(m.canOpenPage('/home', () => false), true);
  // Signing in returns to the page only when the account may open it.
  assert.equal(m.postLoginPath('/admin/users?x=1', ['view_users']), '/admin/users?x=1');
  assert.equal(m.postLoginPath('/admin/settings/roles', ['view_users']), '/home');
  assert.equal(m.postLoginPath('/admin/dashboard', ['view_users', 'view_roles']), '/home');
});

test('Requests is a signed-in page', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'; export {appPaths} from './src/router/appLinks'");
  assert.equal(m.appPaths.requests, '/requests');
  assert.equal(m.isAdminPath('/requests'), false);
  assert.equal(m.postLoginPath('/requests', []), '/requests');
  assert.equal(m.postLoginPath('/admin/requests', []), '/home', 'the old admin address is not forwarded');
  assert.equal(m.postLoginPath('/admin/users', []), '/home');
});

test('an Admin page opens for account names that would not be followed as an address', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'");
  for (const path of ['/admin', '/admin/users', '/admin/servers/plex/home/users/jelly%20fan', '/admin/servers/plex/home/users/100%25'])
    assert.equal(m.isAdminRoute(path), true, path);
  for (const path of ['/administrator', '/home', '/account/admin']) assert.equal(m.isAdminRoute(path), false, path);
  assert.equal(m.postLoginPath('/admin/users/jelly%20fan', []), '/home');
});
