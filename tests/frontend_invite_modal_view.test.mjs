import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Renders the invite dialog without a browser: React is replaced by a small
// hook harness and UI components by their names, so the tree can be inspected.
function load(){
 return loadFrontend("export {InviteModal} from './src/components/invites/InviteModal';export {setAccessToken} from './src/store/authStore';",{mock:{filter:/^react(?:\/jsx-runtime)?$|\/ui\/|^@\/components$|store\/mediaQueryStore$|contexts\/AuthContext$|@fortawesome\/react-fontawesome/,module:path=>(({path:p})=>{
  if(p==='react/jsx-runtime')return{contents:'export const jsx=(type,props,key)=>({type,props,key});export const jsxs=jsx;export const Fragment="fragment";'};
  if(p==='react')return{contents:'export const useState=(v)=>globalThis.inviteView.state(v);export const useEffect=(f,d)=>globalThis.inviteView.effect(f,d);export const useMemo=(f)=>f();export const cloneElement=v=>v;export const useRef=(v)=>globalThis.inviteView.state({current:v})[0];'};
  if(p.endsWith('mediaQueryStore'))return{contents:'export const useMediaQuery=()=>globalThis.inviteDesktop===true;'};
  if(p.endsWith('AuthContext'))return{contents:'export const useAuth=()=>({isAdministrator:true,hasPermission:()=>true,hasAnyPermission:()=>true});'};
  if(p==='@/components')return{contents:'export const ServiceIcon="ServiceIcon";'};
  const names=p.endsWith('/collapsible')?['Collapsible','CollapsibleContent','CollapsibleTrigger']:p.endsWith('/select')?['Select','SelectContent','SelectItem','SelectTrigger','SelectValue']:p.endsWith('react-fontawesome')?['FontAwesomeIcon']:p.endsWith('/responsive-dialog')?['ResponsiveDialog']:[p.split('/').at(-1).replace(/^./,x=>x.toUpperCase())];
  return{contents:names.map(n=>`export const ${n}=${JSON.stringify(n)};`).join('')};
 })({path}).contents}});
}
function nodes(n){return n==null?[]:Array.isArray(n)?n.flatMap(nodes):typeof n==='object'?[n,...nodes(n.props?.children),...nodes(n.props?.footer)]:[n];}
function harness(Component,props){const slots=[],effects=[];let cursor=0,dirty=true,tree;const equal=(a,b)=>a&&b&&a.length===b.length&&a.every((v,i)=>Object.is(v,b[i]));const h={state(v){const i=cursor++;if(!(i in slots))slots[i]=typeof v==='function'?v():v;return[slots[i],next=>{const value=typeof next==='function'?next(slots[i]):next;if(!Object.is(value,slots[i])){slots[i]=value;dirty=true;}}];},effect(f,deps){const i=cursor++;if(!equal(slots[i]?.deps,deps)){effects.push(()=>{slots[i]?.cleanup?.();slots[i]={deps,cleanup:f()};});}},async flush(){for(let i=0;i<30;i++){await new Promise(r=>setImmediate(r));if(dirty){dirty=false;cursor=0;globalThis.inviteView=h;tree=Component(props);for(const f of effects.splice(0))f();}else if(i>2)break;}return tree;},cleanup(){for(const slot of slots)slot?.cleanup?.();}};return h;}
function environment(t){const keys=['window','document','fetch','inviteView','inviteDesktop'];const old=Object.fromEntries(keys.map(k=>[k,globalThis[k]]));t.after(()=>Object.assign(globalThis,old));globalThis.window={location:{origin:'http://mum.test'}};globalThis.document={visibilityState:'visible'};globalThis.fetch=async()=>Response.json({data:[]});}
const text=(tree,value)=>nodes(tree).some(n=>typeof n==='string'&&n.includes(value));

// On a desktop the form is split into sections in a sidebar with a live
// summary; Servers & libraries opens first, other sections keep the same
// fields, and a save without a server says why in the footer and opens the
// server section.
test('desktop invite form uses section sidebar and shows why it cannot save',async t=>{environment(t);globalThis.inviteDesktop=true;const m=await load();m.setAccessToken('session');
 let submitted=0;const h=harness(m.InviteModal,{open:true,onClose(){},onSubmit(){submitted++;}});t.after(()=>h.cleanup());let tree=await h.flush();
 const nav=nodes(tree).find(n=>n.props?.['aria-label']==='Invite sections');assert.ok(nav,'sidebar');
 const buttons=nodes(nav).filter(n=>n.type==='button');assert.deepEqual(buttons.map(b=>nodes(b).find(x=>typeof x==='string')),['Link','Servers & libraries','Limits','Discord','Protection']);
 const current=buttons.filter(b=>b.props['aria-current']==='true');assert.equal(current.length,1);assert.ok(nodes(current[0]).includes('Servers & libraries'));
 assert.ok(!nodes(nav).some(n=>n.props?.title==='Needs attention'),'no warning mark before a save is tried');
 assert.ok(!text(tree,'Select at least one server'),'no footer message before a save is tried');
 for(const label of ['Servers','Libraries','Expires','Max Uses'])assert.ok(text(tree,label),`summary ${label}`);
 buttons[2].props.onClick();tree=await h.flush();
 for(const field of ['Invite Expiration','Maximum Uses','Membership Expiration'])assert.ok(text(tree,field),`limits ${field}`);
 assert.ok(!text(tree,'Custom Path'),'one section at a time');
 const save=nodes(tree).find(n=>n.type==='Button'&&n.key==='submit');await save.props.onClick();tree=await h.flush();
 assert.equal(submitted,0);
 const dialog=nodes(tree).find(n=>n.type==='ResponsiveDialog');
 assert.ok(nodes(dialog.props.footer).some(n=>n.props?.role==='alert'&&nodes(n).some(x=>typeof x==='string'&&x.includes('Select at least one server'))),'save refusal shown in the footer');
 assert.match(dialog.props.footerClassName,/border-destructive bg-destructive\/10/,'footer turns red');
 const after=nodes(nodes(tree).find(n=>n.props?.['aria-label']==='Invite sections')).filter(n=>n.type==='button');
 assert.ok(nodes(after.find(b=>b.props['aria-current']==='true')).includes('Servers & libraries'),'server section opens');
});

// Tablets and phones keep one scrolling form with every section stacked.
test('stacked invite form keeps every section in one scroll',async t=>{environment(t);const m=await load();m.setAccessToken('session');
 const h=harness(m.InviteModal,{open:true,onClose(){},onSubmit(){}});t.after(()=>h.cleanup());const tree=await h.flush();
 assert.ok(!nodes(tree).some(n=>n.props?.['aria-label']==='Invite sections'));
 for(const field of ['Custom Path','Servers & libraries','Invite Expiration','Maximum Uses','Advanced Options'])assert.ok(text(tree,field),field);
});

// Editing marks what changed, keeps the footer visible with Update disabled
// until something differs, and holds closing until the change is reset.
test('editing an invite marks changes and holds closing until reset',async t=>{environment(t);globalThis.inviteDesktop=true;const m=await load();m.setAccessToken('session');
 let closed=0;const initialValues={max_uses:5,server_ids:[],grant_library_ids:[]};const h=harness(m.InviteModal,{open:true,isEditing:true,initialValues,onClose(){closed++;},onSubmit(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 const dialog=()=>nodes(tree).find(n=>n.type==='ResponsiveDialog');const marked=()=>nodes(tree).some(n=>n.type?.name==='ChangedMark');const submit=()=>nodes(tree).find(n=>n.key==='submit');
 assert.ok(dialog().props.footer.some(Boolean),'footer visible');assert.equal(submit().props.disabled,true,'nothing to update yet');assert.ok(!nodes(tree).some(n=>n.key==='cancel'),'no Cancel');
 const nav=()=>nodes(tree).find(n=>n.props?.['aria-label']==='Invite sections');nodes(nav()).filter(n=>n.type==='button')[2].props.onClick();tree=await h.flush();assert.ok(!marked());
 nodes(tree).find(n=>n.type==='Input'&&n.props?.type==='number').props.onChange({target:{type:'number',value:'7'}});tree=await h.flush();
 assert.ok(marked(),'Maximum Uses is marked');assert.ok(nodes(nav()).some(n=>n.props?.['aria-label']==='Limits has unsaved changes'));assert.equal(submit().props.disabled,false);assert.ok(text(tree,'Careful — you have unsaved changes!'));
 dialog().props.onOpenChange(false);tree=await h.flush();assert.equal(closed,0,'closing is held');assert.ok(text(tree,'Save or reset your changes before closing.'));assert.match(dialog().props.footerClassName,/border-destructive/);
 nodes(tree).find(n=>n.key==='reset').props.onClick();tree=await h.flush();assert.ok(!marked());assert.equal(submit().props.disabled,true);
 nodes(tree).find(n=>n.type==='Input'&&n.props?.type==='number').props.onChange({target:{type:'number',value:'5'}});tree=await h.flush();assert.ok(!marked(),'typing the saved value back is no change');
 dialog().props.onOpenChange(false);assert.equal(closed,1);
});

// An invite can offer plans instead of servers of its own: it then sends the
// plans only, leaves the length to them and always shows subscriptions.
test('an invite can offer plans to pick from',async t=>{environment(t);globalThis.inviteDesktop=true;const m=await load();m.setAccessToken('session');
 const plan={id:3,revision:2,name:'VIP',description:'',shown:true,price:{amount:500,currency:'USD',every:'month'},year_amount:null,length_days:null,trial_days:7,max_members:null,servers:[{server_id:1,all_libraries:true,library_ids:[],allow_downloads:true,allow_4k_transcode:true,allow_live_tv:false}],request_permissions:[],request_limits:{movie_limit:null,movie_days:7,season_limit:null,season_days:7,album_limit:null,album_days:7},archived_at:null};
 let sent;const h=harness(m.InviteModal,{open:true,onClose(){},onSubmit(v){sent=v;},payFirst:[6],plans:[{...plan,id:6,name:'Max',trial_days:null},{...plan,id:7,name:'Kids',trial_days:null},plan,{...plan,id:4,name:'Old',archived_at:'2026-12-25T10:00:00Z'},{...plan,id:5,name:'Basic'}]});t.after(()=>h.cleanup());let tree=await h.flush();
 const shown=()=>nodes(tree).find(n=>n.type==='Switch'&&n.props['aria-labelledby']==='invite-subscriptions').props;
 assert.deepEqual([shown().checked,shown().disabled],[false,false],'hidden for an invite to servers');
 const choice=nodes(tree).find(n=>n.type?.name==='Choice');assert.equal(choice.props.value,'servers');
 choice.props.onChange('plans');tree=await h.flush();
 assert.deepEqual([shown().checked,shown().disabled],[true,true]);assert.ok(!text(tree,'No servers available'));
 const rows=()=>nodes(nodes(tree).find(n=>n.type==='ul'&&n.props['aria-label']==='Plans')).filter(n=>n.type==='button');
 assert.deepEqual(rows().map(row=>nodes(row).find(x=>typeof x==='string')),['Max','Kids','VIP','Basic'],'archived plans aren’t offered');
 const submit=()=>nodes(tree).find(n=>n.type==='Button'&&n.key==='submit').props.onClick();
 await submit();tree=await h.flush();assert.equal(sent,undefined,'at least one plan is needed');
 for(const i of [0,1]){rows()[i].props.onClick();tree=await h.flush();}
 assert.ok(text(tree,'Max is paid for with Stripe before'));assert.ok(text(tree,'doesn’t collect the payment for Kids'));
 for(const i of [0,1,2,3]){rows()[i].props.onClick();tree=await h.flush();}
 assert.deepEqual(rows().map(row=>row.props['aria-pressed']),[false,false,true,true]);assert.ok(!text(tree,'Stripe'),'a trial has nothing to pay yet');assert.ok(text(tree,'picks one of these plans'));
 nodes(nodes(tree).find(n=>n.props?.['aria-label']==='Invite sections')).filter(n=>n.type==='button')[2].props.onClick();tree=await h.flush();
 assert.ok(!text(tree,'Membership Expiration'));
 await submit();
 assert.deepEqual([sent.plan_ids,sent.server_ids],[[3,5],[]]);
});
