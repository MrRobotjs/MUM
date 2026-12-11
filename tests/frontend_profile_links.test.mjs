import assert from 'node:assert/strict';import test from 'node:test';import{createRequire}from'node:module';import{fileURLToPath}from'node:url';
import {loadFrontend} from './frontendLoader.mjs';
const directory=fileURLToPath(new URL('../frontend/',import.meta.url));
async function load(){return loadFrontend("export * from './src/lib/accountLinks';export * from './src/lib/serviceAccounts';export * from './src/lib/profileLinkController';export {setAccessToken,getAccessToken} from './src/store/authStore';")}
const id=n=>`12345678-1234-1234-1234-${String(n).padStart(12,'0')}`;
const actor=id(1),user=id(2),service=id(3);
const account=()=>({uuid:service,external_username:'Fixture',external_email:'',service_type:'jellyfin',server_name:'Fixture server',server_color:''});
const pair=(linked=false,revision='1')=>({actor_uuid:actor,user_uuid:user,service_uuid:service,role_revision:'1',link_revision:revision,profile_revision:'1',can_link:!linked,can_unlink:linked,can_move:false});
const snapshot=(linked=false,revision='1')=>({actor_uuid:actor,user_uuid:user,role_revision:'1',link_revision:revision,profile_revision:'1',can_link:true,can_unlink:true,linked_accounts:linked?[account()]:[],available_accounts:linked?[]:[account()]});
test('profile link selector and ownership controller',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});
 const setup=async()=>{globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');return a};
 await t.test('one bounded actor/target snapshot drops unrecognized fields',async()=>{const a=await setup();let calls=0;globalThis.fetch=async r=>{calls++;assert.equal(new URL(r.url).pathname,`/api/account-links/${user}/accounts`);return Response.json({data:{...snapshot(),private_token:'secret',available_accounts:[{...account(),password_hash:'secret'}]}})};const p=await a.fetchProfileAccountLinks(actor,user);assert.equal(calls,1);assert.equal(p.available_accounts[0].uuid,service);assert.equal(JSON.stringify(p).includes('secret'),false)});
 await t.test('cross-actor/target, partial, duplicate, over-limit and malformed snapshots fail closed',async()=>{for(const mode of ['actor','target','missing','duplicate','limit','provider','number','inactive']){const a=await setup();globalThis.fetch=async()=>{const d=snapshot();if(mode==='actor')d.actor_uuid=user;if(mode==='target')d.user_uuid=actor;if(mode==='missing')delete d.linked_accounts;if(mode==='duplicate')d.linked_accounts=[account()];if(mode==='limit')d.available_accounts=Array.from({length:1001},account);if(mode==='provider')d.available_accounts[0].service_type=['jellyfin'];if(mode==='number')d.link_revision=1;if(mode==='inactive')d.can_link=false;return Response.json({data:d})};await assert.rejects(a.fetchProfileAccountLinks(actor,user))}});
 await t.test('selector 401 does not rotate, replay or erase a newer session',async()=>{const a=await setup();let calls=0;globalThis.fetch=async()=>{calls++;a.setAccessToken('new');return Response.json({error:{message:'denied'}},{status:401})};await assert.rejects(a.fetchProfileAccountLinks(actor,user));assert.equal(calls,1);assert.equal(a.getAccessToken(),'new')});
 await t.test('pending preflight rejects double clicks and dispatches once after confirmation',async()=>{const a=await setup();let release;const gate=new Promise(resolve=>release=resolve);let writes=0,confirms=0;globalThis.fetch=async r=>{if(r.method==='GET'){await gate;return Response.json({data:pair()})}writes++;return Response.json({data:pair(true,'2')})};const c=new a.ProfileLinkController(actor,user,()=>true);const first=c.change(service,'link',()=>{confirms++;return true});await assert.rejects(c.change(service,'link',()=>true));release();await first;assert.equal(writes,1);assert.equal(confirms,1);assert.equal(c.busy,false)});
 await t.test('cancelled confirmation and changed session dispatch no writes',async()=>{for(const mode of ['cancel','token']){const a=await setup();let writes=0;globalThis.fetch=async r=>{if(r.method!=='GET')writes++;return Response.json({data:pair()})};const c=new a.ProfileLinkController(actor,user,()=>true);const result=c.change(service,'link',()=>{if(mode==='token')a.setAccessToken('new');return mode==='token'});if(mode==='cancel')assert.equal(await result,null);else await assert.rejects(result);assert.equal(writes,0)}});
 await t.test('a disposed profile during preflight never confirms or writes',async()=>{const a=await setup();let active=true,writes=0,confirms=0;globalThis.fetch=async r=>{if(r.method!=='GET')writes++;active=false;return Response.json({data:pair()})};const c=new a.ProfileLinkController(actor,user,()=>active);await assert.rejects(c.change(service,'link',()=>{confirms++;return true}));assert.equal(writes,0);assert.equal(confirms,0)});
 await t.test('uncertain committed write freezes changes until explicit consistent reads; reconciliation never replays',async()=>{const a=await setup();let linked=false,revision='1',writes=0,gets=0;globalThis.fetch=async r=>{if(r.method==='GET'){gets++;return Response.json({data:r.url.endsWith('/accounts')?snapshot(linked,revision):pair(linked,revision)})}writes++;linked=true;revision='2';throw Error('lost committed response')};const c=new a.ProfileLinkController(actor,user,()=>true);await assert.rejects(c.change(service,'link',()=>true),e=>e.uncertain===true);assert.ok(c.uncertain);await assert.rejects(c.change(service,'link',()=>true));const result=await c.reconcile();assert.equal(result.linked,true);assert.equal(c.uncertain,null);assert.equal(writes,1);assert.equal(gets,3)});
 await t.test('changing or failed ownership reads retain the uncertain state',async()=>{const a=await setup();let writes=0;globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:pair()});writes++;throw Error('lost')};const c=new a.ProfileLinkController(actor,user,()=>true);await assert.rejects(c.change(service,'link',()=>true));globalThis.fetch=async r=>Response.json({data:r.url.endsWith('/accounts')?snapshot(true,'3'):pair(true,'2')});await assert.rejects(c.reconcile());assert.ok(c.uncertain);assert.equal(writes,1)});
});

test('owned accounts, the leftover read and moving through the controller', async t => {
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});
 const setup=async()=>{globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');return a};
 const other=id(9);
 await t.test('available accounts carry who owns them and whether they can move',async()=>{
  const a=await setup();
  globalThis.fetch=async()=>Response.json({data:{...snapshot(),available_accounts:[{...account(),owner_uuid:other,owner_name:'tofa-alt',can_move:true},{...account(),uuid:id(5),can_move:false}]}});
  const p=await a.fetchProfileAccountLinks(actor,user);
  assert.deepEqual(p.available_accounts.map(x=>[x.owner,x.can_move]),[[{uuid:other,name:'tofa-alt'},true],[null,false]]);
 });
 await t.test('an owner without a name is shown as an unknown user, not refused',async()=>{
  const a=await setup();
  globalThis.fetch=async()=>Response.json({data:{...snapshot(),available_accounts:[{...account(),owner_uuid:other,can_move:true}]}});
  const p=await a.fetchProfileAccountLinks(actor,user);
  assert.deepEqual(p.available_accounts.map(x=>[x.owner,x.can_move]),[[{uuid:other,name:'Unknown user'},true]]);
 });
 await t.test('a movable account without an owner, or a malformed owner, is refused',async()=>{
  for(const bad of [{...account(),can_move:true},{...account(),owner_uuid:other,owner_name:7,can_move:false},{...account(),owner_uuid:'x',owner_name:'n',can_move:false}]){
   const a=await setup();globalThis.fetch=async()=>Response.json({data:{...snapshot(),available_accounts:[bad]}});
   await assert.rejects(a.fetchProfileAccountLinks(actor,user));
  }
 });
 await t.test('the leftover read reports counts and whether deleting is allowed',async()=>{
  const a=await setup();
  globalThis.fetch=async r=>{assert.equal(new URL(r.url).pathname,`/api/account-links/${other}/leftover`);return Response.json({data:{user_uuid:other,name:'tofa-alt',owned_accounts:0,requests:2,issues:1,can_delete:true}})};
  assert.deepEqual(await a.fetchAccountLeftover(other),{name:'tofa-alt',owned:0,requests:2,issues:1,canDelete:true});
  globalThis.fetch=async()=>Response.json({data:{user_uuid:actor,name:'x',owned_accounts:0,requests:2,issues:1,can_delete:true}});
  await assert.rejects(a.fetchAccountLeftover(other));
  globalThis.fetch=async()=>Response.json({data:{user_uuid:other,name:'x',owned_accounts:-1,requests:2,issues:1,can_delete:true}});
  await assert.rejects(a.fetchAccountLeftover(other));
 });
 await t.test('the controller moves once after confirmation and marks a lost move uncertain',async()=>{
  const a=await setup();let writes=0;
  const movable={actor_uuid:actor,user_uuid:user,service_uuid:service,role_revision:'1',link_revision:'1',profile_revision:'1',can_link:false,can_unlink:false,owner_uuid:other,can_move:true};
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:movable});writes++;assert.ok(r.url.endsWith('/move'));return Response.json({data:{...movable,owner_uuid:undefined,can_move:false,can_unlink:true,link_revision:'2'}})};
  const c=new a.ProfileLinkController(actor,user,()=>true);
  assert.equal(await c.move(service,other,()=>false),null);assert.equal(writes,0);
  const done=await c.move(service,other,p=>p.owner_uuid===other);assert.equal(done.can_unlink,true);assert.equal(writes,1);
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:movable});throw Error('lost')};
  await assert.rejects(c.move(service,other,()=>true));assert.deepEqual(c.uncertain,{service,action:'move'});
 });
 await t.test('a move refuses when the account changed owner since the preview',async()=>{
  const a=await setup();let writes=0,asked=0;
  const moved={actor_uuid:actor,user_uuid:user,service_uuid:service,role_revision:'1',link_revision:'2',profile_revision:'1',can_link:false,can_unlink:false,owner_uuid:id(8),can_move:true};
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:moved});writes++;return Response.json({data:moved})};
  const c=new a.ProfileLinkController(actor,user,()=>true);
  await assert.rejects(c.move(service,other,()=>{asked++;return true}),/Ownership changed since the preview/);
  assert.equal(writes,0);assert.equal(asked,0);assert.equal(c.uncertain,null);
 });
});
