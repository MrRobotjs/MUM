import assert from 'node:assert/strict';
import test from 'node:test';
import {fileURLToPath} from 'node:url';
import {loadFrontend} from './frontendLoader.mjs';
const directory=fileURLToPath(new URL('../frontend/',import.meta.url));
async function load(){return loadFrontend("export * from './src/lib/plexConnection';");}
const owner='11111111-1111-4111-8111-111111111111';
const auth='22222222-2222-4222-8222-222222222222';
const connectionID='33333333-3333-4333-8333-333333333333';
const client='44444444-4444-4444-8444-444444444444';
const now=Date.parse('2026-11-02T12:00:00Z');
const url=`https://app.plex.tv/auth#?clientID=${client}&code=strongCode1234567890&context%5Bdevice%5D%5Bproduct%5D=MUM`;
const profile={uuid:owner,username:'Owner',display_name:'Owner',email:null,user_type:'owner',has_password:true,force_password_change:false,last_login_at:null,plex_authorization_enabled:true,profile_changes_available:false,password_change_available:true,email_change_available:true,profile_revision:1,email_verified:false};
const pending={id:auth,status:'pending',expires_at:'2026-11-02T12:10:00Z',revision:2,authorization_url:url};
const verified={id:auth,status:'verified',expires_at:pending.expires_at,revision:4,account:{id:'2',username:'Reader'}};
const connected={id:connectionID,account_id:'2',username:'Reader',status:'active',verified_at:'2026-11-02T12:00:00Z',on_server:true};
function respond(data,status=200){return Response.json({data},{status});}

test('Plex account linking uses the server account confirmation response',async t=>{
 const previousFetch=globalThis.fetch; const previousWindow=globalThis.window;
 globalThis.window={location:{origin:'http://mum.test'}};
 t.after(()=>{globalThis.fetch=previousFetch;globalThis.window=previousWindow;});
 const paths=[];
 globalThis.fetch=async req=>{const path=new URL(req.url).pathname; paths.push(path); if(path.endsWith('/confirm')) return respond({account_id:'2',username:'Reader',linked:1}); if(path.endsWith('/poll')) return respond(verified); return respond(pending,201);};
 const api=await load(); const attempt=await api.startPlexAccountLink(); const checked=await api.pollPlexAccountLink(attempt); await api.confirmPlexAccountLink(checked);
 assert.deepEqual(paths,['/api/plex/authorizations',`/api/plex/authorizations/${auth}/poll`,`/api/plex/authorizations/${auth}/confirm`]);
});

test('Plex authorization only permits the fixed safe destination', async () => {
 const api=await load();
 assert.equal(api.plexAuthorizationURL(url),url);
 for (const bad of [url.replace('app.plex.tv','evil.invalid'),url+'&forwardUrl=bad',url.replace('https:','javascript:'),url+'&code=duplicate']) assert.throws(()=>api.plexAuthorizationURL(bad));
});

test('Plex account linking rejects mismatched or malformed server responses', async t => {
 const previousFetch=globalThis.fetch; const previousWindow=globalThis.window;
 globalThis.window={location:{origin:'http://mum.test'}};
 t.after(()=>{globalThis.fetch=previousFetch;globalThis.window=previousWindow;});
 const api=await load();
 globalThis.fetch=async()=>respond({...verified,id:client});
 await assert.rejects(api.pollPlexAccountLink(pending),/Invalid Plex authorization/);
 globalThis.fetch=async()=>respond({account_id:'9',linked:1});
 await assert.rejects(api.confirmPlexAccountLink(verified),/Unexpected Plex account confirmation/);
 await assert.rejects(api.confirmPlexAccountLink(pending),/not been verified/);
});
