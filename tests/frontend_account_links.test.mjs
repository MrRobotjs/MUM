import assert from 'node:assert/strict';import test from 'node:test';import{createRequire}from'node:module';import{fileURLToPath}from'node:url';
import {loadFrontend} from './frontendLoader.mjs';
const directory=fileURLToPath(new URL('../frontend/',import.meta.url));
async function load(){return loadFrontend("export * from './src/lib/accountLinks';export {setAccessToken,getAccessToken} from './src/store/authStore';")}
const id=n=>`12345678-1234-1234-1234-${String(n).padStart(12,'0')}`;
const actor=id(1),user=id(2),service=id(3);
const dto=()=>({actor_uuid:actor,user_uuid:user,service_uuid:service,role_revision:'1',link_revision:'9007199254740993',profile_revision:'1',can_link:true,can_unlink:false,can_move:false});
test('guarded account link client',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});
 const setup=async()=>{globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');return a};
 await t.test('exact scoped GET and single PUT with precise revisions, projected fields and consumed selection',async()=>{
  const a=await setup();let writes=0;globalThis.fetch=async r=>{assert.equal(new URL(r.url).pathname,`/api/account-links/${user}/${service}`);if(r.method==='GET')return Response.json({data:{...dto(),private_token:'secret'}});writes++;assert.equal(r.method,'PUT');const body=await r.json();assert.equal(body.link_revision,'9007199254740993');assert.equal(body.expected_user_uuid,user);assert.equal(body.expected_service_uuid,service);return Response.json({data:{...dto(),link_revision:'9007199254740994',can_link:false,can_unlink:true}})};
  const selection=await a.prepareAccountLink(actor,user,service);assert.ok(Object.isFrozen(selection));assert.equal('private_token' in selection,false);const result=await a.changeAccountLink(selection,'link');assert.equal(result.can_unlink,true);await assert.rejects(a.changeAccountLink(selection,'link'));await assert.rejects(a.changeAccountLink(result,'unlink'));assert.equal(writes,1);
 });
 await t.test('unlink uses the same guarded body and DELETE',async()=>{const a=await setup();globalThis.fetch=async r=>r.method==='GET'?Response.json({data:{...dto(),can_link:false,can_unlink:true}}):(assert.equal(r.method,'DELETE'),Response.json({data:{...dto(),link_revision:'9007199254740994'}}));await a.changeAccountLink(await a.prepareAccountLink(actor,user,service),'unlink')});
 await t.test('cross-actor/target/service, missing, unsafe and contradictory capabilities are rejected',async()=>{for(const mode of ['actor','user','service','missing','number','unsafe','both']){const a=await setup();globalThis.fetch=async()=>{const d=dto();if(mode==='actor')d.actor_uuid=user;if(mode==='user')d.user_uuid=actor;if(mode==='service')d.service_uuid=user;if(mode==='missing')delete d.can_link;if(mode==='number')d.link_revision=1;if(mode==='unsafe')d.link_revision='9223372036854775808';if(mode==='both')d.can_unlink=true;return Response.json({data:d})};await assert.rejects(a.prepareAccountLink(actor,user,service))}});
 await t.test('changed token, false capability and forged selections dispatch no mutation',async()=>{const a=await setup();let writes=0;globalThis.fetch=async r=>{if(r.method!=='GET')writes++;return Response.json({data:dto()})};const s=await a.prepareAccountLink(actor,user,service);await assert.rejects(a.changeAccountLink({...s},'link'));await assert.rejects(a.changeAccountLink(s,'unlink'));a.setAccessToken('new');await assert.rejects(a.changeAccountLink(s,'link'));assert.equal(writes,0)});
 await t.test('lost response freezes selection and does not replay',async()=>{const a=await setup();let writes=0;globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:dto()});writes++;throw Error('lost')};const s=await a.prepareAccountLink(actor,user,service);await assert.rejects(a.changeAccountLink(s,'link'),e=>e.uncertain===true);await assert.rejects(a.changeAccountLink(s,'link'));assert.equal(writes,1)});
 await t.test('401/403/409 never refresh or replay; newer token is preserved',async()=>{for(const status of [401,403,409]){const a=await setup();let writes=0;globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:dto()});writes++;a.setAccessToken('new');return Response.json({error:{message:'rejected'}},{status})};const s=await a.prepareAccountLink(actor,user,service);await assert.rejects(a.changeAccountLink(s,'link'),e=>e.uncertain===false);assert.equal(writes,1);assert.equal(a.getAccessToken(),'new')}});
 await t.test('malformed success and lost session are uncertain outcomes',async()=>{for(const mode of ['stale','target','token']){const a=await setup();globalThis.fetch=async r=>{const d=dto();if(r.method!=='GET'){d.can_link=false;d.can_unlink=true;if(mode!=='stale')d.link_revision='9007199254740994';if(mode==='target')d.user_uuid=actor;if(mode==='token')a.setAccessToken('new')}return Response.json({data:d})};await assert.rejects(a.changeAccountLink(await a.prepareAccountLink(actor,user,service),'link'),e=>e.uncertain===true)}});
});

test('unlinking the last way to sign in sends the acknowledgement; other changes never do', async t => {
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});
 for (const last of [true,false]) {
  globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');
  let body;
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:{...dto(),can_link:false,can_unlink:true,last_sign_in:last}});body=await r.json();return Response.json({data:{...dto(),link_revision:'9007199254740994'}});};
  const selection=await a.prepareAccountLink(actor,user,service);
  assert.equal(selection.last_sign_in,last);
  await a.changeAccountLink(selection,'unlink');
  assert.equal(body.acknowledge_last_sign_in,last?true:undefined);
 }
 globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');
 globalThis.fetch=async()=>Response.json({data:{...dto(),last_sign_in:'yes'}});
 await assert.rejects(a.prepareAccountLink(actor,user,service));
});

const other=id(4);
const owned=()=>({...dto(),can_link:false,owner_uuid:other,can_move:true,move_last_sign_in:false});
test('moving a server account from its current owner', async t => {
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});
 const setup=async()=>{globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');return a};
 await t.test('one POST to the move route naming the expected owner; the selection is consumed',async()=>{
  const a=await setup();let writes=0,body;
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:owned()});writes++;assert.equal(r.method,'POST');assert.equal(new URL(r.url).pathname,`/api/account-links/${user}/${service}/move`);body=await r.json();return Response.json({data:{...dto(),can_link:false,can_unlink:true,link_revision:'9007199254740994'}})};
  const s=await a.prepareAccountLink(actor,user,service);
  assert.equal(s.owner_uuid,other);assert.equal(s.can_move,true);
  const result=await a.moveAccountLink(s);
  assert.equal(result.can_unlink,true);assert.equal(body.expected_owner_uuid,other);assert.equal(body.acknowledge_last_sign_in,undefined);
  await assert.rejects(a.moveAccountLink(s));assert.equal(writes,1);
 });
 await t.test('acknowledges only when the move removes the owner’s last sign-in',async()=>{
  const a=await setup();let body;
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:{...owned(),move_last_sign_in:true}});body=await r.json();return Response.json({data:{...dto(),can_link:false,can_unlink:true,link_revision:'9007199254740994'}})};
  await a.moveAccountLink(await a.prepareAccountLink(actor,user,service));
  assert.equal(body.acknowledge_last_sign_in,true);
 });
 await t.test('no move without can_move; contradictory move capabilities are rejected',async()=>{
  const a=await setup();let writes=0;
  globalThis.fetch=async r=>{if(r.method!=='GET')writes++;return Response.json({data:dto()})};
  await assert.rejects(a.moveAccountLink(await a.prepareAccountLink(actor,user,service)));assert.equal(writes,0);
  for(const bad of [{...owned(),owner_uuid:undefined},{...owned(),can_link:true},{...owned(),can_move:'yes'},{...owned(),owner_uuid:'nope'},{...owned(),move_blocked:'other'}]){
   globalThis.fetch=async()=>Response.json({data:bad});await assert.rejects(a.prepareAccountLink(actor,user,service));
  }
  globalThis.fetch=async()=>Response.json({data:{...owned(),can_move:false,move_blocked:'plex_connection'}});
  await assert.rejects(a.prepareAccountLink(actor,user,service));
 });
 await t.test('a lost move response is uncertain and never replayed',async()=>{
  const a=await setup();let writes=0;
  globalThis.fetch=async r=>{if(r.method==='GET')return Response.json({data:owned()});writes++;throw Error('lost')};
  const s=await a.prepareAccountLink(actor,user,service);
  await assert.rejects(a.moveAccountLink(s),e=>e.uncertain===true);await assert.rejects(a.moveAccountLink(s));assert.equal(writes,1);
 });
});
