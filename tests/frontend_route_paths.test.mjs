import test from 'node:test';
import assert from 'node:assert/strict';
import {loadFrontend} from './frontendLoader.mjs';
test('canonical return paths and guard precedence', async()=>{
 const m=await loadFrontend("export * from './src/router/routePaths'; export {resolvePath} from '@tanstack/react-router';");
 for(const p of ['/x/..//evil.test/a','/x/%2e%2e//evil.test/a','/x/..//admin/users','//evil.test','https://evil.test','/\\evil.test','/ok\\bad','/ok\nbad','/%5c%5cevil.test','/%0a','/%zz','/login','/login/','/%6cogin','/a/../login?x=1','/login%2f','/account?x=%0a','/account#%5c','/login#x','/login?x=1',null,42,'/'+'x'.repeat(2048)]) assert.equal(m.safeNextPath(p),null,String(p));
 for(const p of ['/x/..//evil.test/a','/x/%2e%2e//evil.test/a','/x/..//admin/users']) assert.equal(m.postLoginPath(p,false),'/home');
 for(const p of ['/admin/../account?tab=profile#name','/account?next=https://example.test#ok','/home']) assert.equal(new URL(m.safeNextPath(p),'https://mum.invalid').origin,'https://mum.invalid');
 assert.equal(m.safeNextPath('/admin/../account?tab=profile#name'),'/account?tab=profile#name');
 assert.equal(m.safeNextPath('/account?next=https://example.test#ok'),'/account?next=https://example.test#ok');
 for(const p of ['/admin','/admin/users','/%61dmin/users','/x/../admin/users?x=1']) { assert.equal(m.isAdminPath(p),true,p);assert.equal(m.postLoginPath(p,false),'/home'); }
 for(const p of ['/administrator','/home?next=/admin','/account#/admin']) assert.equal(m.isAdminPath(p),false);
 assert.equal(m.resolvePath('/', '/login/'),'/login');
 assert.equal(m.postLoginPath('/admin/users',true),'/admin/users');assert.equal(m.postLoginPath(undefined,true),'/home');
 const base={loading:false,unauthorized:false,failed:false,signedIn:true,hasAdminAccess:false};
 for(const [state,require,want] of [[base,'signed-in','allow'],[base,'admin','home'],[{...base,hasAdminAccess:true},'admin','allow'],[{...base,loading:true,unauthorized:true},'admin','loading'],[{...base,unauthorized:true,failed:true},'admin','login'],[{...base,failed:true,signedIn:false},'admin','error'],[{...base,failed:true},'admin','error'],[{...base,signedIn:false},'admin','login']])assert.equal(m.guardDecision(state,require),want);
});






test('Requests is a signed-in page', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'; export {appPaths} from './src/router/appLinks'");
  assert.equal(m.appPaths.requests, '/requests');
  assert.equal(m.isAdminPath('/requests'), false);
  assert.equal(m.postLoginPath('/requests', false), '/requests');
  assert.equal(m.postLoginPath('/admin/requests', false), '/home', 'the old admin address is not forwarded');
  assert.equal(m.postLoginPath('/admin/users', false), '/home');
});

test('an Admin page opens for account names that would not be followed as an address', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'");
  for (const path of ['/admin', '/admin/users', '/admin/servers/plex/home/users/jelly%20fan', '/admin/servers/plex/home/users/100%25'])
    assert.equal(m.isAdminRoute(path), true, path);
  for (const path of ['/administrator', '/home', '/account/admin']) assert.equal(m.isAdminRoute(path), false, path);
  assert.equal(m.postLoginPath('/admin/users/jelly%20fan', false), '/home');
});
