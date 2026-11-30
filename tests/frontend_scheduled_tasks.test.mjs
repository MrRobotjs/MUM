import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';
const actor='12345678-1234-1234-1234-123456789abc';
const task=(scope)=>({server_id:1,server_name:'Fixture',provider:'plex',scope,revision:1,server_revision:0,enabled:true,interval_seconds:3600,state:'scheduled',next_run_time:'2026-11-03T13:00:00Z',started_at:null,finished_at:null,last_code:'NEVER_RUN',attempts:0});
const snapshot=()=>({actor_uuid:actor,configuration_available:false,runtime_available:true,checkpoint_error:false,generated_at:'2026-11-03T12:00:00Z',tasks:[task('users'),task('libraries')]});
test('independent server refresh tasks are validated and kept separate',async()=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;
 try {globalThis.window={location:{origin:'http://mum.test'}};const api=await loadFrontend("export * from './src/lib/scheduledTasks';export {setAccessToken} from './src/store/authStore';");api.setAccessToken('session');
 globalThis.fetch=async()=>Response.json({data:snapshot()});const result=await api.fetchScheduledTasks(actor);assert.deepEqual(result.tasks.map(t=>t.scope),['users','libraries']);assert.equal(result.tasks[0].provider,'plex');
 globalThis.fetch=async()=>{const p=snapshot();p.tasks=[{...task('users'),provider:'tofa'}];return Response.json({data:p})};assert.equal((await api.fetchScheduledTasks(actor)).tasks[0].provider,'tofa');
 for(const invalid of ['duplicate','scope','provider']){globalThis.fetch=async()=>{const p=snapshot();if(invalid==='duplicate')p.tasks[1].scope='users';if(invalid==='scope')p.tasks[0].scope='other';if(invalid==='provider')p.tasks[0].provider='unknown';return Response.json({data:p})};await assert.rejects(api.fetchScheduledTasks(actor))}
 } finally {globalThis.fetch=oldFetch;globalThis.window=oldWindow}
});
test('libraries tasks list the libraries waiting to sync and those a running sync reads',async()=>{
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;
 try {globalThis.window={location:{origin:'http://mum.test'}};const api=await loadFrontend("export * from './src/lib/scheduledTasks';export {setAccessToken} from './src/store/authStore';");api.setAccessToken('session');
 const running={...task('libraries'),state:'running',started_at:'2026-11-03T12:00:00Z',progress:{library:'Movies',phase:'items',done:1,total:2,current:''}};
 globalThis.fetch=async()=>{const p=snapshot();p.tasks=[task('users'),{...running,queued_library_ids:[4,9],run_library_ids:[3]}];return Response.json({data:p})};
 let [users,libraries]=(await api.fetchScheduledTasks(actor)).tasks;
 assert.deepEqual(users.queued_library_ids,[]);assert.equal(users.run_library_ids,null);
 assert.deepEqual(libraries.queued_library_ids,[4,9]);assert.deepEqual(libraries.run_library_ids,[3]);
 globalThis.fetch=async()=>{const p=snapshot();p.tasks=[running];return Response.json({data:p})};
 [libraries]=(await api.fetchScheduledTasks(actor)).tasks;
 assert.equal(libraries.run_library_ids,null,'a whole-server run');
 for(const bad of [{queued_library_ids:[0]},{queued_library_ids:'4'},{run_library_ids:[1.5]}]){globalThis.fetch=async()=>{const p=snapshot();p.tasks=[{...running,...bad}];return Response.json({data:p})};await assert.rejects(api.fetchScheduledTasks(actor))}
 } finally {globalThis.fetch=oldFetch;globalThis.window=oldWindow}
});
test('refresh progress is read for running tasks and its wording follows the phase',async()=>{
 const api=await loadFrontend("export * from './src/lib/scheduledTasks';export {refreshProgressText} from './src/components/settings/RefreshProgress';");
 assert.equal(api.readRefreshProgress(undefined),null);
 assert.throws(()=>api.readRefreshProgress({library:'Movies',phase:'items',done:1,total:2}));
 const items=api.refreshProgressText('libraries',{library:'Movies',phase:'items',done:1240,total:3100,current:''});
 assert.equal(items.line,'Movies');assert.equal(items.percent,40);assert.match(items.detail,/1,240 of 3,100 items/);
 const unknown=api.refreshProgressText('libraries',{library:'Movies',phase:'items',done:200,total:0,current:''});
 assert.equal(unknown.percent,undefined);assert.match(unknown.detail,/200 items read/);
 const shows=api.refreshProgressText('libraries',{library:'TV',phase:'episodes',done:11,total:80,current:'Breaking Bad'});
 assert.equal(shows.line,'TV — episodes: Breaking Bad');assert.equal(shows.detail,'12 of 80 shows');
 assert.equal(api.refreshProgressText('users',{library:'',phase:'list',done:0,total:0,current:''}).line,'Reading the users list');
 const books=api.refreshProgressText('libraries',{library:'Comics',phase:'books',done:2,total:16,current:'Cable'});
 assert.equal(books.line,'Comics — books: Cable');assert.equal(books.detail,'3 of 16 series');
});
