import test from 'node:test';
import assert from 'node:assert/strict';
import { loadFrontend } from './frontendLoader.mjs';

test('timeline folds only consecutive same-actor lifecycle events', async () => {
 const { groupIssueTimeline } = await loadFrontend("export { groupIssueTimeline } from './src/lib/issues';");
 const post=(id,kind='fixed',actor_run=1)=>({id,kind,actor_run,author:'Alex'});
 for(const n of [1,2,3,4,5]) {
   const items = groupIssueTimeline(Array.from({length:n},(_,i)=>post(i+1)));
   assert.equal(items.length,n);
   assert.equal(items.some(item=>item.kind==='collapsed'),false);
 }
 let groups=groupIssueTimeline(Array.from({length:6},(_,i)=>post(i+1)));
 assert.deepEqual(groups.map(x=>x.kind === 'collapsed' ? x.posts.map(p=>p.id) : x.post.id),[1,2,[3,4],5,6]);
 groups=groupIssueTimeline(Array.from({length:7},(_,i)=>post(i+1)));
 assert.deepEqual(groups.map(x=>x.kind === 'collapsed' ? x.posts.map(p=>p.id) : x.post.id),[1,2,[3,4,5],6,7]);
 for(const boundary of [post(4,'message'),post(4,'duplicate'),post(4,'progress'),post(4,'fixed',2),post(4,'fixed',null)]) {
   groups=groupIssueTimeline([post(1),post(2),post(3),boundary,post(5),post(6),post(7)]);
   assert.equal(groups.some(x=>x.kind==='collapsed'),false);
 }
 groups=groupIssueTimeline(Array.from({length:6},(_,i)=>post(6-i)));
 assert.deepEqual(groups.map(x=>x.kind === 'collapsed' ? x.posts.map(p=>p.id) : x.post.id),[6,5,[4,3],2,1]);
});
