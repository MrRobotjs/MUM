import assert from 'node:assert/strict';import test from 'node:test';import{createRequire}from'node:module';import{fileURLToPath}from'node:url';
import {loadFrontend} from './frontendLoader.mjs';
const directory=fileURLToPath(new URL('../frontend/',import.meta.url));
async function load(){return loadFrontend("export * from './src/lib/profileMetadata';export {setAccessToken,getAccessToken} from './src/store/authStore';")}
const actor='12345678-1234-1234-1234-123456789abc',target='12345678-1234-1234-1234-123456789def';
const dto=()=>({id:1,uuid:target,user_type:'local',username:'Fixture',display_name:'Fixture',email:'',is_active:true,access_expires_at:null,created_at:'2026-11-03T12:00:00Z',notes:'',server_id:null,server_nickname:'',service_type:'',linked_service_count:0,roles:[{id:'visible',name:'Visible name',color:'#123abc',icon:'fa-solid fa-star',badge_style:'outline',description:null,administrator:true},{id:'member',name:'Member',color:null,icon:null,badge_style:'default',description:null,administrator:false}],admin_access_waiting:false,libraries:[],has_all_libraries:false,library_policy_known:false,linked_local_user:null,allow_4k_transcode:null,is_purge_whitelisted:null,mum_last_login_at:null});
test('current profile projection and unknown capabilities',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});const setup=async()=>{globalThis.window={location:{origin:'http://mum.test'}};const a=await load();a.setAccessToken('session');return a};
 await t.test('known identity fields project while absent security/policy remains unknown',async()=>{const a=await setup();globalThis.fetch=async r=>{assert.equal(new URL(r.url).pathname,`/api/users/${target}`);return Response.json({data:dto()})};const p=await a.fetchProfileMetadata(actor,target);assert.equal(p.uuid,target);assert.equal(p.linked_service_count,0);for(const field of ['has_password','used_invite','allow_downloads','force_password_change','last_activity_at'])assert.equal(field in p,false,field);assert.equal(p.last_login_at,null);assert.equal(p.access_expires_at,null);assert.deepEqual(p.roles[0],{id:'visible',name:'Visible name',color:'#123abc',icon:'fa-solid fa-star',badge_style:'outline',description:null,administrator:true});assert.equal(p.roles[1].administrator,false);assert.equal(p.admin_access_waiting,false);assert.equal(p.capabilities.resetPassword,false);assert.equal(p.capabilities.manageLinks,false);assert.equal('stream_stats' in p,false);assert.equal('history' in p,false);assert.equal('service_accounts' in p,false)});
 await t.test('unrecognized credentials, metrics and capability claims are never passed through',async()=>{const a=await setup();globalThis.fetch=async()=>Response.json({data:{...dto(),password_hash:'private',has_password:true,used_invite:false,total_plays:500,capabilities:{resetPassword:true,manageLinks:true},stream_stats:{global:{plays_24h:10}}}});const p=await a.fetchProfileMetadata(actor,target);assert.equal(JSON.stringify(p).includes('private'),false);assert.equal('has_password' in p,false);assert.equal('used_invite' in p,false);assert.equal(p.capabilities.resetPassword,false);assert.equal('total_plays' in p,false)});
 await t.test('service metadata and explicit current primary account are distinct from human identity',async()=>{const a=await setup();globalThis.fetch=async()=>Response.json({data:{...dto(),user_type:'service',is_purge_whitelisted:false,server_id:1,server_nickname:'Fixture server',service_type:'emby',linked_local_user:{uuid:actor,username:'Owner',display_name:'Owner',password_hash:'private'}}});const p=await a.fetchProfileMetadata(actor,target);assert.equal(p.server_id,1);assert.deepEqual(p.service_types,['emby']);assert.equal(p.linked_local_user.uuid,actor);assert.equal(JSON.stringify(p).includes('private'),false)});
 await t.test('cross-target, partial, unsafe numeric and inconsistent identity metadata fail closed',async()=>{for(const mode of ['target','missing','id','kind','kind-array','parent','role','role-array','role-id','date','array']){const a=await setup();globalThis.fetch=async()=>{const p=dto();if(mode==='target')p.uuid=actor;if(mode==='missing')delete p.is_active;if(mode==='id')p.id=9007199254740992;if(mode==='kind')p.server_id=1;if(mode==='kind-array')p.user_type=['local'];if(mode==='parent')p.linked_local_user={uuid:actor,username:'owner',display_name:'owner'};if(mode==='role')p.roles[1].badge_style='unsafe';if(mode==='role-array')p.roles[1].badge_style=['default'];if(mode==='role-id')p.roles[0].id='bad id';if(mode==='date')p.created_at='bad';return Response.json({data:mode==='array'?[p]:p})};await assert.rejects(a.fetchProfileMetadata(actor,target))}});
 await t.test('human and service expiry are explicit while malformed or absent expiry fails closed',async()=>{const a=await setup();globalThis.fetch=async()=>Response.json({data:{...dto(),access_expires_at:'2099-01-01T00:00:00Z'}});assert.equal((await a.fetchProfileMetadata(actor,target)).access_expires_at,'2099-01-01T00:00:00Z');for(const value of [undefined,'bad','2099-02-30T00:00:00Z',false]){globalThis.fetch=async()=>Response.json({data:{...dto(),access_expires_at:value}});await assert.rejects(a.fetchProfileMetadata(actor,target))}globalThis.fetch=async()=>Response.json({data:{...dto(),user_type:'service',is_purge_whitelisted:false,server_id:1,server_nickname:'Fixture server',service_type:'emby',access_expires_at:'2099-01-01T00:00:00Z'}});assert.equal((await a.fetchProfileMetadata(actor,target)).access_expires_at,'2099-01-01T00:00:00Z');globalThis.fetch=async()=>Response.json({data:{...dto(),user_type:'service',is_purge_whitelisted:false,server_id:1,server_nickname:'Fixture server',service_type:'emby',access_expires_at:'bad'}});await assert.rejects(a.fetchProfileMetadata(actor,target))});
 await t.test('invalid targets make no request and multiline notes remain legitimate text',async()=>{const a=await setup();let calls=0;globalThis.fetch=async()=>{calls++;return Response.json({data:{...dto(),notes:'One\nTwo\tThree'}})};await assert.rejects(a.fetchProfileMetadata(actor,'../other'));assert.equal(calls,0);assert.equal((await a.fetchProfileMetadata(actor,target)).notes,'One\nTwo\tThree')});
 await t.test('failed and late reads never replay, rotate or retain a newer session',async()=>{for(const mode of ['401','403','lost','token','cancel']){const a=await setup(),abort=new AbortController();let calls=0;globalThis.fetch=async r=>{calls++;assert.equal(r.method,'GET');if(mode==='lost')throw Error('lost');if(mode==='token')a.setAccessToken('newer');if(mode==='cancel')abort.abort();if(mode==='401'||mode==='403')return Response.json({error:{message:'denied'}},{status:Number(mode)});return Response.json({data:dto()})};await assert.rejects(a.fetchProfileMetadata(actor,target,abort.signal));assert.equal(calls,1);assert.equal(a.getAccessToken(),mode==='token'?'newer':'session')}});
});
test('Overseerr capability follows the server-side profile kind only',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});globalThis.window={location:{origin:'http://mum.test'}};
 const service=(provider)=>({...dto(),user_type:'service',is_purge_whitelisted:false,server_id:1,server_nickname:'Fixture server',service_type:provider});
 for(const [row,expected] of [[service('plex'),true],[service('emby'),false],[{...dto(),capabilities:{overseerr:true}},false]]){const a=await load();a.setAccessToken('session');globalThis.fetch=async()=>Response.json({data:row});assert.equal((await a.fetchProfileMetadata(actor,target)).capabilities.overseerr,expected)}
});
test('library access status must be explicit',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});globalThis.window={location:{origin:'http://mum.test'}};
 const a=await load();a.setAccessToken('session');
 for(const value of [false,true]){globalThis.fetch=async()=>Response.json({data:{...dto(),library_policy_known:value}});assert.equal((await a.fetchProfileMetadata(actor,target)).library_policy_known,value)}
 for(const value of [undefined,null,'yes']){globalThis.fetch=async()=>Response.json({data:{...dto(),library_policy_known:value}});await assert.rejects(a.fetchProfileMetadata(actor,target))}
});
test('4K transcoding policy is shown for server accounts and fails closed otherwise',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});globalThis.window={location:{origin:'http://mum.test'}};
 const service=value=>({...dto(),user_type:'service',is_purge_whitelisted:false,server_id:1,server_nickname:'Fixture server',service_type:'jellyfin',allow_4k_transcode:value});
 for(const value of [false,true,null]){const a=await load();a.setAccessToken('session');globalThis.fetch=async()=>Response.json({data:service(value)});assert.equal((await a.fetchProfileMetadata(actor,target)).allow_4k_transcode,value);}
 // A MUM account has no 4K policy; a missing or malformed value is rejected.
 for(const data of [{...dto(),allow_4k_transcode:false},service(undefined),service('no')]){const a=await load();a.setAccessToken('session');globalThis.fetch=async()=>Response.json({data});await assert.rejects(a.fetchProfileMetadata(actor,target),/4K/);}
});
test('purge protection is shown for server accounts and fails closed otherwise',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});globalThis.window={location:{origin:'http://mum.test'}};
 const service=value=>({...dto(),user_type:'service',server_id:1,server_nickname:'Fixture server',service_type:'plex',allow_4k_transcode:true,is_purge_whitelisted:value});
 for(const value of [false,true]){const a=await load();a.setAccessToken('session');globalThis.fetch=async()=>Response.json({data:service(value)});assert.equal((await a.fetchProfileMetadata(actor,target)).is_purge_whitelisted,value);}
 const a=await load();a.setAccessToken('session');globalThis.fetch=async()=>Response.json({data:dto()});assert.equal((await a.fetchProfileMetadata(actor,target)).is_purge_whitelisted,null);
 // A MUM account has no protection; a missing or malformed value is rejected.
 for(const data of [{...dto(),is_purge_whitelisted:true},service(undefined),service(null),service('yes')]){const a=await load();a.setAccessToken('session');globalThis.fetch=async()=>Response.json({data});await assert.rejects(a.fetchProfileMetadata(actor,target),/purge protection/);}
});

test('a server account shows its media server IDs; a MUM account never claims one',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});globalThis.window={location:{origin:'http://mum.test'}};
 const a=await load();a.setAccessToken('session');
 const service=extra=>({...dto(),user_type:'service',server_id:1,server_nickname:'Fixture server',service_type:'plex',allow_4k_transcode:true,is_purge_whitelisted:false,...extra});
 globalThis.fetch=async()=>Response.json({data:service({external_user_id:'42',external_user_alt_id:'a1b2c3d4e5f60718'})});
 const p=await a.fetchProfileMetadata(actor,target);
 assert.equal(p.external_user_id,'42');assert.equal(p.external_user_alt_id,'a1b2c3d4e5f60718');
 globalThis.fetch=async()=>Response.json({data:service({external_user_id:'42',external_user_alt_id:null})});
 assert.equal((await a.fetchProfileMetadata(actor,target)).external_user_alt_id,null);
 globalThis.fetch=async()=>Response.json({data:service({avatar_url:'/api/user-avatars/7?expires=1&sig=abc'})});
 assert.equal((await a.fetchProfileMetadata(actor,target)).avatar_url,'/api/user-avatars/7?expires=1&sig=abc');
 globalThis.fetch=async()=>Response.json({data:service({})});
 assert.equal((await a.fetchProfileMetadata(actor,target)).avatar_url,null);
 for(const data of [service({avatar_url:'https://plex.tv/users/x/avatar'}),service({avatar_url:'/api/user-avatars/7'}),service({external_user_id:''}),service({external_user_id:7}),service({external_user_alt_id:'bad\nid'}),{...dto(),external_user_id:'42'}]){
  globalThis.fetch=async()=>Response.json({data});
  await assert.rejects(a.fetchProfileMetadata(actor,target));
 }
});

test('the last MUM sign-in is read from the profile and a malformed one is rejected',async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow});globalThis.window={location:{origin:'http://mum.test'}};
 const a=await load();a.setAccessToken('session');
 globalThis.fetch=async()=>Response.json({data:{...dto(),mum_last_login_at:'2026-12-19T15:48:25Z'}});
 assert.equal((await a.fetchProfileMetadata(actor,target)).last_login_at,'2026-12-19T15:48:25Z');
 for(const value of [undefined,'bad',7]){globalThis.fetch=async()=>Response.json({data:{...dto(),mum_last_login_at:value}});await assert.rejects(a.fetchProfileMetadata(actor,target),/sign-in/);}
});
