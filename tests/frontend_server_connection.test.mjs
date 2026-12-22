import assert from 'node:assert/strict';
import test from 'node:test';
import {fileURLToPath} from 'node:url';
import {readFileSync} from 'node:fs';
import {loadFrontend} from './frontendLoader.mjs';
async function load(){return loadFrontend("export * from './src/lib/serverConnection';export {setAccessToken} from './src/store/authStore';");}
const receipt=(extra={})=>({success:true,server_id:1,revision:3,checked_at:'2026-11-05T00:00:00Z',server:{name:'Fixture',version:'1.0',api_key:'private'},...extra});
test('current saved-server connection checks',async t=>{
 const previous={window:globalThis.window,fetch:globalThis.fetch};t.after(()=>Object.assign(globalThis,previous));globalThis.window={location:{origin:'http://mum.test'}};
 const setup=async()=>{const m=await load();m.setAccessToken('session');return m;};
 await t.test('one revision-bound POST yields a projected committed receipt',async()=>{
  const m=await setup();let calls=0;globalThis.fetch=async r=>{calls++;assert.equal(new URL(r.url).pathname,'/api/servers/1/test-connection');assert.equal(r.method,'POST');assert.deepEqual(await r.json(),{expected_server_revision:3});return Response.json({data:receipt()});};
  assert.deepEqual(await m.checkServerConnection(1,3,()=>true),{server_id:1,revision:3,checked_at:'2026-11-05T00:00:00Z',name:'Fixture',version:'1.0'});assert.equal(calls,1);
 });
 await t.test('foreign revisions/servers and malformed receipts cannot be success',async()=>{
  const m=await setup();for(const extra of [{server_id:2},{revision:4},{success:false},{checked_at:'invalid'},{server:null}]){globalThis.fetch=async()=>Response.json({data:receipt(extra)});await assert.rejects(m.checkServerConnection(1,3,()=>true),/unconfirmed/);}
 });
 await t.test('refusals, provider failure and lost replies never refresh or replay',async()=>{
  const m=await setup();for(const status of [401,403,409,502,0]){let calls=0;globalThis.fetch=async()=>{calls++;if(!status)throw Error('lost');return Response.json({error:{message:'private upstream secret'}},{status});};await assert.rejects(m.checkServerConnection(1,3,()=>true),e=>!e.message.includes('private')&&/Refresh/.test(e.message));assert.equal(calls,1);}
 });
 await t.test('concurrent admission and session/selection changes discard late results',async()=>{
  for(const change of ['session','selection']){const m=await setup();let finish,current=true,calls=0;globalThis.fetch=()=>{calls++;return new Promise(resolve=>finish=resolve);};const pending=m.checkServerConnection(1,3,()=>current);await assert.rejects(m.checkServerConnection(1,3,()=>current),/pending/);if(change==='session')m.setAccessToken('new-session');else current=false;finish(Response.json({data:receipt()}));await assert.rejects(pending,/unconfirmed/);assert.equal(calls,1);}
 });
 await t.test('invalid selection and cancellation prevent dispatch',async()=>{
  const m=await setup();let calls=0;globalThis.fetch=async()=>{calls++;return Response.json({data:receipt()});};for(const [id,revision,current] of [[0,3,true],[1.5,3,true],[1,-1,true],[1,3,false]])await assert.rejects(m.checkServerConnection(id,revision,()=>current));const abort=new AbortController();abort.abort();await assert.rejects(m.checkServerConnection(1,3,()=>true,abort.signal));assert.equal(calls,0);
 });
});
test('a connection test result holds until a tested field changes',async()=>{
 const {connectionFieldsKey:key}=await load();
 const tested={url:'https://media.test',api_key:'k',server_nickname:'One',public_url:'',overseerr_enabled:false,overseerr_url:'https://requests.test',overseerr_api_key:''};
 for(const other of [{server_nickname:'Two'},{public_url:'https://public.test'},{is_active:false},{overseerr_url:'https://other.test'},{url:' https://media.test '}])assert.equal(key({...tested,...other}),key(tested),JSON.stringify(other));
 for(const changed of [{url:'https://other.test'},{api_key:'k2'},{overseerr_enabled:true},{password:'p'}])assert.notEqual(key({...tested,...changed}),key(tested),JSON.stringify(changed));
 const overseerr={...tested,overseerr_enabled:true};
 assert.notEqual(key({...overseerr,overseerr_api_key:'o'}),key(overseerr));
});
test('server forms keep a passed test and the edit page tests only changed connection settings',()=>{
 const file=path=>readFileSync(new URL(`../frontend/src/${path}`,import.meta.url),'utf8');
 for(const path of ['components/servers/ServerAddForm.tsx','pages/AdminSettingsMediaServerEditPage.tsx']){const view=file(path);assert.doesNotMatch(view,/setConnectionTestStatus\('idle'\)/,path);assert.match(view,/connectionTest\.key === connectionFieldsKey\(values\)/,path);}
 assert.match(file('pages/AdminSettingsMediaServerEditPage.tsx'),/disabled=\{!canTestConnection \|\|/);
});

// Editing a server shows neither its locked service type nor an on/off
// switch (the Media Servers card has it), so saving never sends is_active and
// cannot undo a switch flipped on the card. The connection test sits at the
// bottom right of the card with its hint on the left.
test('the server edit page leaves the switch to the card and puts the test at the bottom right',()=>{
 const view=readFileSync(new URL('../frontend/src/pages/AdminSettingsMediaServerEditPage.tsx',import.meta.url),'utf8');
 assert.doesNotMatch(view,/label="Service Type"/);
 assert.doesNotMatch(view,/is_active/);
 assert.match(view,/sm:justify-end sm:gap-3">\s*<span className="text-xs text-muted-foreground sm:text-right">\{connectionTestHint\}<\/span>\s*<Button/);
});
