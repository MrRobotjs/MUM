import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const id=n=>`12345678-1234-4234-8234-${String(n).padStart(12,'0')}`;
const actor=id(1),user=id(2),link=id(3);
const view=(over={})=>({actor_uuid:actor,user_uuid:user,connection:{id:link,account_id:'42',username:'reader',verified_at:'2026-12-01T00:00:00Z'},last_sign_in:false,...over});
const load=()=>loadFrontend("export * from './src/lib/adminPlexConnection';export {setAccessToken} from './src/store/authStore';");

test("an administrator disconnects the Plex link that was shown, acknowledging the last-way-in warning only when it applied", async t=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;t.after(()=>{globalThis.fetch=oldFetch;globalThis.window=oldWindow;});
 for(const last of [false,true]){
  globalThis.window={location:{origin:'http://mum.test'}};const m=await load();m.setAccessToken('session');
  let sent;
  globalThis.fetch=async r=>{const path=new URL(r.url).pathname;if(r.method==='GET'){assert.equal(path,`/api/users/${user}/plex-connection`);return Response.json({data:view({last_sign_in:last})});}
   assert.equal(path,`/api/users/${user}/plex-connection/disconnect`);sent=await r.json();return Response.json({data:{id:link,status:'revoked'}});};
  const shown=await m.readAdminPlexConnection(actor,user);
  assert.equal(shown.last_sign_in,last);
  await m.disconnectAdminPlex(shown);
  assert.deepEqual(sent,{expected_connection_id:link,acknowledge_last_sign_in:last});
  await assert.rejects(m.disconnectAdminPlex(shown),'a read is used once');
 }
});

test('unexpected Plex link details are refused', async()=>{
 const m=await load();
 for(const bad of [view({actor_uuid:user}),view({last_sign_in:'no'}),view({connection:{id:'x',account_id:'42',username:'reader',verified_at:'t'}}),view({connection:{id:link,account_id:'abc',username:'reader',verified_at:'t'}})]){
  assert.throws(()=>m.parseAdminPlexConnection(bad,actor,user));
 }
 assert.equal(m.parseAdminPlexConnection(view({connection:null}),actor,user).connection,null);
});
