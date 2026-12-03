import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const receipt = (id, outcome='updated') => ({id, revision:'1', state:'completed', action:'set_purge_protection', warnings:[], effects:[], results:[{uuid:'u',outcome,reason:''}], summary:{updated:outcome==='updated'?1:0,deleted:0,unchanged:0,skipped:0,failed:outcome==='failed'?1:0,unknown:outcome==='unknown'?1:0,pending:0}});
const requests = [{label:'Expiration',ids:['u'],intent:{action:'clear_expiration'}},{label:'Purge protection',ids:['u'],intent:{action:'set_purge_protection',purge_protected:true}}];

test('reviewed edits stop after an uncertain dispatch and preserve the receipt', async () => {
 const m=await loadFrontend("export {runReviewedEdits} from './src/lib/reviewedEdits';");
 const calls=[];
 const client={async prepare(ids,intent){calls.push('prepare:'+intent.action);return {...receipt('r1'),state:'prepared',summary:{...receipt('r1').summary,pending:1}};},async execute(){calls.push('execute');throw Error('network lost');}};
 const result=await m.runReviewedEdits(client,requests,()=>{});
 assert.deepEqual(calls,['prepare:clear_expiration','execute']);
 assert.equal(result[0].status,'uncertain');assert.equal(result[0].receipt.id,'r1');assert.equal(result[1].status,'not_started');
});

test('reviewed edits execute each confirmed action once', async () => {
 const m=await loadFrontend("export {runReviewedEdits} from './src/lib/reviewedEdits';");
 let n=0;const client={async prepare(){return {...receipt('r'+(++n)),state:'prepared',summary:{...receipt('x').summary,pending:1}};},async execute(r){return receipt(r.id);}};
 const results=await m.runReviewedEdits(client,requests,()=>{});
 assert.deepEqual(results.map(r=>r.status),['completed','completed']);assert.equal(n,2);
});

test('reviewed edits stop on a failed user and do not run later actions', async () => {
 const m=await loadFrontend("export {runReviewedEdits} from './src/lib/reviewedEdits';");
 let count=0;const client={async prepare(){count++;return {...receipt('r1'),state:'prepared',summary:{...receipt('r1').summary,pending:1}};},async execute(){return receipt('r1','failed');}};
 const results=await m.runReviewedEdits(client,requests,()=>{});
 assert.deepEqual(results.map(r=>r.status),['failed','not_started']);assert.equal(count,1);
});

test('cannot dispatch when the receipt cannot be saved', async () => {
 const m=await loadFrontend("export {runReviewedEdits} from './src/lib/reviewedEdits';");
 let dispatched=false;const client={async prepare(){return {...receipt('r1'),state:'prepared',summary:{...receipt('r1').summary,pending:1}};},async execute(){dispatched=true;return receipt('r1');}};
 const results=await m.runReviewedEdits(client,requests,()=>{throw Error('Storage unavailable');});
 assert.equal(dispatched,false);assert.equal(results[0].status,'failed');assert.equal(results[0].receipt.id,'r1');assert.equal(results[1].status,'not_started');
});

test('an operation with warnings is sent only after they are accepted', async () => {
 const m=await loadFrontend("export {runReviewedEdits} from './src/lib/reviewedEdits';");
 const warned=()=>({...receipt('r1'),state:'prepared',warnings:['One of these links is the only way its owner signs in to MUM.'],summary:{...receipt('r1').summary,pending:1}});
 let executed=0;const seen=[];
 const client={async prepare(){return warned();},async execute(r){executed++;return receipt(r.id);}};
 const declined=await m.runReviewedEdits(client,requests.slice(0,1),()=>{},120000,r=>{seen.push(r.warnings[0]);return false;});
 assert.equal(executed,0);assert.equal(declined[0].status,'failed');assert.match(declined[0].message,/Nothing was changed/);assert.equal(seen.length,1);
 const accepted=await m.runReviewedEdits(client,requests.slice(0,1),()=>{},120000,()=>true);
 assert.equal(executed,1);assert.equal(accepted[0].status,'completed');
});
