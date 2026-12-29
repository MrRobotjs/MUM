import assert from 'node:assert/strict';
import test from 'node:test';
import {fileURLToPath} from 'node:url';
import {loadFrontend} from './frontendLoader.mjs';
const directory=fileURLToPath(new URL('../frontend/',import.meta.url));
async function load(){
 return loadFrontend("export {EditUsersModal} from './src/components/users/EditUsersModal';export {setAccessToken} from './src/store/authStore';",{mock:{filter:/^react(?:\/jsx-runtime)?$|\/ui\/|UserAvatar$|ServiceIcon$|ServerIcon$|PersonServers$|common\/Badge$|contexts\/(AuthContext|AlertContext)$|hooks\/useUserServers$|store\/mediaQueryStore$|@fortawesome\/react-fontawesome/,module:path=>(({path:p})=>{
 if(p==='react/jsx-runtime')return{contents:'export const jsx=(type,props,key)=>({type,props,key});export const jsxs=jsx;export const Fragment="fragment";'};
 if(p==='react')return{contents:'export const useState=(v)=>globalThis.editView.state(v);export const useRef=(v)=>globalThis.editView.ref(v);export const useEffect=(f,d)=>globalThis.editView.effect(f,d);export const useMemo=(f)=>f();export const useSyncExternalStore=(s,r)=>r();'};
 if(p.endsWith('AlertContext'))return{contents:'export const useAlerts=()=>({success:m=>globalThis.editAlerts.push(["success",m]),error:m=>globalThis.editAlerts.push(["error",m])});'};
 if(p.endsWith('AuthContext'))return{contents:'export const useAuth=()=>({user:{uuid:"actor"},hasPermission:p=>!globalThis.editPermissions||globalThis.editPermissions.includes(p)});'};
 if(p.endsWith('mediaQueryStore'))return{contents:'export const useMediaQuery=()=>globalThis.editDesktop===true;'};
 if(p.endsWith('useUserServers'))return{contents:'const servers=[];export const useUserServers=()=>({servers:globalThis.editServers??servers});'};
 const names=p.endsWith('/select')?['Select','SelectContent','SelectItem','SelectTrigger','SelectValue']:p.endsWith('/alert')?['Alert','AlertDescription','AlertTitle']:p.endsWith('/popover')?['Popover','PopoverContent','PopoverTrigger']:p.endsWith('react-fontawesome')?['FontAwesomeIcon']:p.endsWith('/responsive-dialog')?['ResponsiveDialog']:p.endsWith('PersonServers')?['ServerBadge','ServerChip']:[p.split('/').at(-1).replace(/^./,x=>x.toUpperCase())];
 return{contents:names.map(n=>`export const ${n}=${JSON.stringify(n)};`).join('')};
 })({path}).contents}});
}
// The dialog's own layout pieces have no hooks; they are rendered so their
// contents can be inspected like the dialog's.
const rendered=new Set(['ServerAccessCard','EditFeaturesSection','EditReviewCard','ResultBanner','ChangeRow','PeopleChips','GroupedPeople','Pill','Avatar','ReviewSection','WhoRow','StatusPill','AccountChips','AccountAvatar','LibraryChange','ChangeRow']);
function nodes(n){return n==null?[]:Array.isArray(n)?n.flatMap(nodes):typeof n==='object'?(rendered.has(n.type?.name)?[n,...nodes(n.type(n.props))]:[n,...nodes(n.props?.children),...nodes(n.props?.footer)]):[n];}
function harness(Component,props){const slots=[],effects=[];let cursor=0,dirty=true,tree;const equal=(a,b)=>a&&b&&a.length===b.length&&a.every((v,i)=>Object.is(v,b[i]));const h={state(v){const i=cursor++;if(!(i in slots))slots[i]=typeof v==='function'?v():v;return[slots[i],next=>{const value=typeof next==='function'?next(slots[i]):next;if(!Object.is(value,slots[i])){slots[i]=value;dirty=true;}}];},ref(v){const i=cursor++;return slots[i]??=( {current:v});},effect(f,deps){const i=cursor++;if(!equal(slots[i]?.deps,deps)){effects.push(()=>{slots[i]?.cleanup?.();slots[i]={deps,cleanup:f()};});}},async flush(){for(let i=0;i<30;i++){await new Promise(r=>setImmediate(r));if(dirty){dirty=false;cursor=0;globalThis.editView=h;tree=Component(props);for(const f of effects.splice(0))f();}else if(i>2)break;}return tree;},update(next){props={...props,...next};dirty=true;},get tree(){return tree;},cleanup(){for(const slot of slots)slot?.cleanup?.();}};return h;}
const receipt={id:'good',revision:'1',state:'running',action:'delete_users',results:[],summary:{updated:0,deleted:0,unchanged:0,skipped:0,failed:0,unknown:0,pending:1},warnings:[],effects:[]};
const userServer=(id,server_nickname,service_type,capabilities)=>({id,server_nickname,service_type,color:'#123456',effective_active:true,capabilities});
// A Jellyfin account on the server Box, and blocking its 4K transcoding in Features.
const boxUser={uuid:'u',user_type:'service',display_name:'u',server_id:1,server_nickname:'Box',service_type:'jellyfin',allow_downloads:true,allow_live_tv:false,plex_home:null,allow_4k_transcode:true};
async function blockFourK(h,tree){const nav=nodes(tree).find(n=>n.props?.['aria-label']==='Edit actions');nodes(nav).find(n=>n.type==='button'&&nodes(n).includes('Features')).props.onClick();tree=await h.flush();nodes(tree).find(n=>n.type==='Switch'&&n.props?.id==='feature-1-allow_4k_transcode').props.onCheckedChange(false);return h.flush();}
function environment(t){const keys=['window','document','localStorage','fetch','editView','setTimeout','clearTimeout'];const old=Object.fromEntries(keys.map(k=>[k,globalThis[k]]));t.after(()=>Object.assign(globalThis,old));globalThis.window={location:{origin:'http://mum.test'}};globalThis.document={visibilityState:'visible'};const saved=new Map();globalThis.localStorage={getItem:k=>saved.get(k)??null,setItem:(k,v)=>saved.set(k,v)};const timers=new Map();let id=0;globalThis.setTimeout=(f,ms)=>{timers.set(++id,{f,ms});return id};globalThis.clearTimeout=id=>timers.delete(id);return{saved,timers};}
// Apply Changes asks to confirm, then sends one prepare and one execute,
// read-only polling until the result settles, a toast, then the dialog closes.
// Deleting people deletes all of their server accounts. Deleting server accounts
// only asks about each person left with none: keep or delete their MUM account.
test('delete under Server access asks what to delete, reviews the accounts by server, then deletes once',async t=>{const {timers}=environment(t);globalThis.editAlerts=[];const m=await load();m.setAccessToken('session');const oldConfirm=globalThis.confirm;globalThis.confirm=()=>{throw Error('no browser confirm');};t.after(()=>{globalThis.confirm=oldConfirm;});const calls=[];const base={id:'op',revision:'1',action:'delete_users',warnings:[],effects:[]};const people={person:{uuid:'person',user_type:'local',display_name:'helloworld'},plex:{uuid:'plex',user_type:'service',display_name:'hw_plex',server_id:1,server_nickname:'Plex++',service_type:'plex',linked_local_user:{uuid:'person',display_name:'helloworld'},linked_accounts:[{uuid:'tofa'}]},tofa:{uuid:'tofa',user_type:'service',display_name:'hw_tofa',server_id:2,server_nickname:'Tofa++',service_type:'tofa',linked_local_user:{uuid:'person',display_name:'helloworld'},linked_accounts:[{uuid:'plex'}]}};let prepared;globalThis.fetch=async request=>{const path=new URL(request.url).pathname;calls.push(request.method+' '+path);const who=path.match(/^\/api\/users\/(person|plex|tofa)$/);if(who)return Response.json({data:people[who[1]]});if(path==='/api/users/edit/prepare'){prepared=JSON.parse(await request.text());return Response.json({data:{...base,state:'prepared',results:[{uuid:'person',outcome:'pending',reason:''}],summary:{updated:0,deleted:0,unchanged:0,skipped:0,failed:0,unknown:0,pending:2}}});}if(path==='/api/edit-operations/op/execute')return Response.json({data:{...base,revision:'2',state:'running',results:[],summary:{updated:0,deleted:0,unchanged:0,skipped:0,failed:0,unknown:0,pending:2}}});if(path==='/api/edit-operations/op')return Response.json({data:{...base,revision:'3',state:'completed',results:[{uuid:'person',outcome:'deleted',reason:''},{uuid:'plex',outcome:'deleted',reason:''}],summary:{updated:0,deleted:2,unchanged:0,skipped:0,failed:0,unknown:0,pending:0}}});throw Error('unexpected '+path);};let completed=0;const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_server_access',selectedUserIds:new Set(['person','plex','tofa']),onClose(){},onComplete(){completed++;}});t.after(()=>h.cleanup());await h.flush();nodes(h.tree).find(n=>n.props?.value==='unchanged'&&n.props?.onValueChange).props.onValueChange('delete');await h.flush();await h.flush();const words=tree=>nodes(tree).filter(n=>typeof n==='string').join(' ');const question=tree=>nodes(tree).find(n=>n.type?.name==='LastServerAccountChoice');let tree=h.tree;const radios=nodes(tree).filter(n=>n.type==='input'&&n.props?.name==='delete-scope');assert.deepEqual(radios.map(n=>n.props.value),['everything','servers']);assert.equal(radios[0].props.checked,true);assert.equal(nodes(tree).filter(n=>n.type==='ServerChip').length,0,'deleting people deletes all of their server accounts');assert.match(words(tree),/Deletes 1 MUM account and removes 2 server accounts from 2 servers\./);assert.deepEqual(question(tree).props.people,[]);radios[1].props.onChange();tree=await h.flush();let chips=nodes(tree).filter(n=>n.type==='ServerChip');assert.deepEqual(chips.map(c=>[c.props.label,c.props.count,c.props.on]),[['Plex++',1,true],['Tofa++',1,true]]);assert.match(words(tree),/Removes 2 server accounts from 2 servers\./);assert.deepEqual(question(tree).props.people,[{uuid:'person',name:'helloworld'}]);chips[1].props.onToggle();tree=await h.flush();assert.match(words(tree),/Removes 1 server account from 1 server\./);assert.match(words(tree),/Accounts on Tofa\+\+ stay on their servers\./);assert.deepEqual(question(tree).props.people,[],'still on Tofa++');nodes(tree).filter(n=>n.type==='ServerChip')[1].props.onToggle();tree=await h.flush();nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();assert.ok(!nodes(tree).some(n=>n.key==='apply'),'review waits for the answer');assert.match(globalThis.editAlerts.map(a=>a[1]).join(' '),/Choose whether to keep the MUM accounts/);question(tree).props.onChange('delete');tree=await h.flush();assert.match(words(tree),/Deletes 1 MUM account and removes 2 server accounts from 2 servers\./);nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();const apply=nodes(tree).find(n=>n.key==='apply');assert.equal(apply.props.variant,'destructive');assert.match(nodes(apply).filter(n=>typeof n==='string').join(''),/Delete 3 accounts/);let text=nodes(tree).filter(n=>typeof n==='string').join(' ');assert.match(text,/MUM accounts/);assert.ok(nodes(tree).some(n=>n.type==='ServerBadge'&&n.props.label==='Plex++'),'server accounts are grouped under their server');const done=apply.props.onClick();for(let i=0;i<10&&!completed;i++){await h.flush();for(const [id,timer] of [...timers]){timers.delete(id);timer.f();}}await done;assert.deepEqual(calls.filter(c=>!c.startsWith('GET /api/users/')),['POST /api/users/edit/prepare','POST /api/edit-operations/op/execute','GET /api/edit-operations/op']);assert.deepEqual([...prepared.user_uuids??prepared.ids??[]].sort(),['person','plex','tofa']);assert.equal(completed,1);});
test('skipped users are reported with plain reasons instead of success',async t=>{environment(t);const m=await loadFrontend("export * from './src/lib/editOperations';");const r={id:'x',revision:'1',state:'completed',action:'delete_users',warnings:[],effects:[],results:[{uuid:'a',outcome:'deleted',reason:''},{uuid:'b',outcome:'skipped',reason:'protected_owner'}],summary:{updated:0,deleted:1,unchanged:0,skipped:1,failed:0,unknown:0,pending:0}};assert.equal(m.editOutcomeMessage([r]),'1 done, 1 skipped. Reasons: the owner account.');assert.equal(m.editOutcomeMessage([{...r,results:[r.results[0]],summary:{...r.summary,skipped:0}}]),null);});
test('link picker includes page two and ignores failed reads from closed selection',async t=>{environment(t);const m=await load();m.setAccessToken('session');let rejectOld,rejectOldCatalogue;let ownerReads=0;const paths=[];globalThis.fetch=async request=>{const u=new URL(request.url);paths.push(u.pathname+u.search);if(u.pathname==='/api/users/old')return new Promise((resolve,reject)=>{rejectOld=reject;});if(u.pathname==='/api/users/new')return Response.json({data:{uuid:'new',user_type:'service',username:'service',linked_local_user:null}});const kind=u.searchParams.get('user_type'),page=u.searchParams.get('page');if(kind==='owner'&&ownerReads++===0)return new Promise((resolve,reject)=>{rejectOldCatalogue=reject;});return Response.json({data:kind==='local'?(page==='1'?Array.from({length:100},(_,i)=>({uuid:'first-'+i,username:'First destination '+i,user_type:'local'})):[{uuid:'second',username:'Second destination',user_type:'local'}]):[],meta:{pagination:{total_pages:kind==='local'?2:0}}});};const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_local_link',selectedUserIds:new Set(['old']),onClose(){}});t.after(()=>h.cleanup());await h.flush();h.update({isOpen:false});await h.flush();h.update({isOpen:true,selectedUserIds:new Set(['new'])});await h.flush();rejectOld(Error('obsolete failure'));rejectOldCatalogue(Error('obsolete catalogue failure'));await h.flush();const text=nodes(h.tree).filter(n=>typeof n==='string').join(' ');assert.match(text,/Second destination/);assert.doesNotMatch(text,/obsolete (?:catalogue )?failure/);assert.ok(paths.some(p=>p.includes('user_type=local&page=2')));});

// Extend and Clear only apply to users with an expiration date. The dialog
// reads every selected user's date, greys both out when none has one, and
// otherwise says how many they apply to.
test('expiration actions follow the selected users\' dates',async t=>{environment(t);const m=await load();m.setAccessToken('session');
 const lib=await loadFrontend("export * from './src/lib/editOperations';");
 assert.equal(lib.editExpiryNote(null),null);
 assert.equal(lib.editExpiryNote({total:5,dated:0}),null);
 assert.equal(lib.editExpiryNote({total:5,dated:5}),null);
 assert.equal(lib.editExpiryNote({total:5,dated:1}),'Applies to 1 of 5 selected users. The other 4 have no expiration date and will be left as they are.');
 assert.equal(lib.editExpiryNote({total:2,dated:1}),'Applies to 1 of 2 selected users. The other 1 has no expiration date and will be left as they are.');
 const done={id:'x',revision:'1',state:'completed',action:'extend_access',warnings:[],effects:[],summary:{updated:1,deleted:0,unchanged:4,skipped:0,failed:0,unknown:0,pending:0},results:[{uuid:'a',outcome:'updated',reason:''},...['b','c','d','e'].map(uuid=>({uuid,outcome:'unchanged',reason:'no_expiration'}))]};
 assert.equal(lib.editOutcomeMessage([done]),null);
 assert.equal(lib.editExpiryOutcome('Extended access by 30 days',[done]),'Extended access by 30 days for 1 user; 4 skipped (no expiration date)');
 assert.equal(lib.editExpiryOutcome('Cleared expiration date',[{...done,results:[done.results[0]]}]),'Cleared expiration date for 1 user');
 let dated=null;const asked=[];
 globalThis.fetch=async request=>{const u=new URL(request.url);asked.push(u.pathname);if(u.pathname==='/api/users/edit/review')return Response.json({data:{operation_ids:[]}});const body=await request.json();assert.equal(u.pathname,'/api/users/edit/expiry');return Response.json({data:{users:body.user_uuids.map((uuid,i)=>({uuid,access_expires_at:i===0?dated:null}))}});};
 const items=tree=>Object.fromEntries(nodes(tree).filter(n=>n?.type==='SelectItem'&&['set','extend','clear'].includes(n.props.value)).map(n=>[n.props.value,Boolean(n.props.disabled)]));
 const text=tree=>nodes(tree).filter(n=>typeof n==='string').join(' ');
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_expiration',selectedUserIds:new Set(['a','b']),onClose(){}});t.after(()=>h.cleanup());
 let tree=await h.flush();
 assert.deepEqual(items(tree),{set:false,extend:true,clear:true});
 assert.match(text(tree),/None of the selected users have\s+an expiration date/);
 dated='2099-01-01T00:00:00Z';h.update({selectedUserIds:new Set(['a','b','c'])});tree=await h.flush();
 assert.deepEqual(items(tree),{set:false,extend:false,clear:false});
 assert.doesNotMatch(text(tree),/None of the selected users/);
 assert.deepEqual(asked,['/api/users/edit/review','/api/users/edit/expiry','/api/users/edit/expiry']);
});

// On a desktop the actions are a sidebar: each one is a button, the chosen one
// is marked current and its settings show beside the list.
test('the edit actions follow what the signed-in account may do',async t=>{environment(t);globalThis.editDesktop=true;t.after(()=>{delete globalThis.editDesktop;delete globalThis.editPermissions;});globalThis.fetch=async()=>Response.json({data:{}});const m=await load();m.setAccessToken('session');
 const labels=['Library access','Features','Expiration','Purge protection','Linked accounts','Server access'];
 for(const [permissions,want] of [[['view_users','link_accounts'],['Linked accounts']],[['view_users','delete_users'],['Server access']],[['view_users','edit_users'],labels.filter(l=>l!=='Linked accounts')]]){
  globalThis.editPermissions=permissions;const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'',selectedUserIds:new Set(['u']),onClose(){}});const tree=await h.flush();
  const nav=nodes(tree).find(n=>n.props?.['aria-label']==='Edit actions');const shown=nodes(nav).filter(n=>n.type==='button').flatMap(b=>nodes(b)).filter(n=>labels.includes(n));
  assert.deepEqual(shown.sort(),[...want].sort(),permissions.join());h.cleanup();
 }
});
test('desktop lists the actions in a sidebar beside the chosen action',async t=>{environment(t);globalThis.editDesktop=true;t.after(()=>{delete globalThis.editDesktop;});globalThis.fetch=async()=>Response.json({data:{}});const m=await load();m.setAccessToken('session');
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 const nav=nodes(tree).find(n=>n.props?.['aria-label']==='Edit actions');assert.ok(nav,'sidebar');
 const buttons=nodes(nav).filter(n=>n.type==='button');assert.equal(buttons.length,6);assert.ok(!buttons.some(b=>nodes(b).includes('Delete users')),'delete lives under Server access');assert.ok(nodes(tree).some(n=>typeof n==='string'&&n.startsWith('Choose an action on the left')));
 buttons.find(b=>nodes(b).includes('Purge protection')).props.onClick();tree=await h.flush();
 const current=nodes(tree).filter(n=>n.type==='button'&&n.props?.['aria-current']==='true');assert.equal(current.length,1);assert.ok(nodes(current[0]).includes('Purge protection'));
 assert.ok(nodes(tree).some(n=>n.type==='h4'&&nodes(n).includes('Purge protection')),'settings panel heading');assert.ok(!nodes(tree).some(n=>n.props?.id==='action'),'no dropdown on a desktop');
});

test('retains changes in multiple actions and reviews them together',async t=>{environment(t);globalThis.editDesktop=true;t.after(()=>{delete globalThis.editDesktop;});globalThis.fetch=async request=>Response.json({data:new URL(request.url).pathname==='/api/users/u'?boxUser:{}});globalThis.editAlerts=[];const m=await load();m.setAccessToken('session');
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_purge_protection',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='unchanged').props.onValueChange('protect');tree=await h.flush();
 tree=await blockFourK(h,tree);
 assert.ok(nodes(tree).some(n=>n.props?.['aria-label']==='Purge protection has unsaved changes'));
 nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();
 const text=nodes(tree).filter(n=>typeof n==='string').join(' ');assert.match(text,/Purge protection/);assert.match(text,/4K transcoding/);assert.ok(nodes(tree).some(n=>n.key==='apply'));
});

test('changed options are marked and closing with drafts is held until reset',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];const oldConfirm=globalThis.confirm;let confirms=0;globalThis.confirm=()=>{confirms++;return false};t.after(()=>{delete globalThis.editDesktop;globalThis.confirm=oldConfirm});globalThis.fetch=async()=>Response.json({data:{}});const m=await load();m.setAccessToken('session');let closed=0;
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_purge_protection',selectedUserIds:new Set(['u']),onClose(){closed++}});t.after(()=>h.cleanup());let tree=await h.flush();
 const dialog=()=>nodes(tree).find(n=>n.props?.onOpenChange&&n.props?.footerClassName!==undefined);const marked=()=>nodes(tree).some(n=>n.type?.name==='ChangedMark'||n.props?.['aria-label']==='Changed');const text=()=>nodes(tree).filter(n=>typeof n==='string').join(' ');
 assert.ok(!marked(),'nothing marked before a change');assert.ok(dialog().props.footer.some(Boolean),'the footer stays visible');assert.ok(!nodes(tree).some(n=>n.key==='cancel'),'no Cancel without changes');
 nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='unchanged').props.onValueChange('protect');tree=await h.flush();assert.ok(marked(),'the changed option is marked');assert.match(text(),/Careful — you have unsaved changes!/);assert.ok(!nodes(tree).some(n=>n.key==='cancel'),'no Cancel button');
 dialog().props.onOpenChange(false);tree=await h.flush();assert.equal(closed,0,'closing is held');assert.equal(confirms,0,'no browser confirm');assert.match(text(),/Review or reset your changes before closing\./);assert.match(dialog().props.footerClassName,/border-destructive/);
 nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='protect').props.onValueChange('unchanged');tree=await h.flush();assert.ok(!marked());assert.equal(nodes(tree).find(n=>n.key==='review').props.disabled,true,'Review stays visible but disabled');assert.doesNotMatch(dialog().props.footerClassName,/border-destructive/);dialog().props.onOpenChange(false);assert.equal(closed,1);
});
test('a changed selection blocks review until drafts are reset',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];t.after(()=>{delete globalThis.editDesktop;});globalThis.fetch=async()=>Response.json({data:{}});const m=await load();m.setAccessToken('session');
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_purge_protection',selectedUserIds:new Set(['a']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='unchanged').props.onValueChange('protect');tree=await h.flush();h.update({selectedUserIds:new Set(['b'])});tree=await h.flush();
 assert.ok(nodes(tree).some(n=>n.props?.role==='alert'&&nodes(n).some(x=>typeof x==='string'&&x.includes('selection changed'))));assert.equal(nodes(tree).find(n=>n.key==='review').props.disabled,true);
 nodes(tree).find(n=>n.key==='reset').props.onClick();tree=await h.flush();assert.equal(nodes(tree).find(n=>n.key==='review').props.disabled,true,'Review stays visible but disabled');
});

test('unresolved operation status must be reviewed before another batch',async t=>{const {saved}=environment(t);saved.set('mum.edit.actor',JSON.stringify(['pending-id']));globalThis.editDesktop=true;globalThis.editAlerts=[];t.after(()=>{delete globalThis.editDesktop;});const m=await load();m.setAccessToken('session');
 globalThis.fetch=async()=>Response.json({data:{...receipt,id:'pending-id',state:'needs_review',summary:{...receipt.summary,pending:0,unknown:1},results:[{uuid:'u',outcome:'unknown',reason:'remote_outcome_uncertain'}]}});
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());const tree=await h.flush();const text=nodes(tree).filter(n=>typeof n==='string').join(' ');assert.match(text,/A change from last time isn't confirmed/);assert.match(text,/Not confirmed/);assert.doesNotMatch(text,/pending-id/,'the reference stays in technical details');nodes(tree).find(n=>n.key==='details').props.onClick();const detailed=await h.flush();assert.ok(nodes(detailed).some(n=>typeof n==='string'&&n.includes('pending-id')));assert.equal(nodes(tree).find(n=>n.key==='acknowledge').props.disabled,true);
});

test('applying a reviewed batch sends each action once and shows results',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];t.after(()=>{delete globalThis.editDesktop;});const m=await load();m.setAccessToken('session');const calls=[];let count=0;
 globalThis.fetch=async request=>{const u=new URL(request.url);if(u.pathname==='/api/users/u')return Response.json({data:boxUser});const body=await request.json();calls.push({path:u.pathname,body});if(u.pathname==='/api/users/edit/prepare'){count++;return Response.json({data:{...receipt,id:'op'+count,state:'prepared',revision:'1',action:body.operation.action,results:[{uuid:'u',outcome:'pending',reason:''}]}})};if(u.pathname.startsWith('/api/edit-operations/'))return Response.json({data:{...receipt,id:u.pathname.split('/')[3],state:'completed',revision:'2',summary:{updated:1,deleted:0,unchanged:0,skipped:0,failed:0,unknown:0,pending:0},results:[{uuid:'u',outcome:'updated',reason:''}]}});throw Error('unexpected request');};
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_purge_protection',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='unchanged').props.onValueChange('protect');tree=await h.flush();tree=await blockFourK(h,tree);nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();await nodes(tree).find(n=>n.key==='apply').props.onClick();tree=await h.flush();
 assert.deepEqual(calls.filter(c=>c.path==='/api/users/edit/prepare').map(c=>c.body.operation.action),['set_4k_transcode','set_purge_protection']);assert.equal(calls.filter(c=>c.path.endsWith('/execute')).length,2);assert.ok(nodes(tree).some(n=>typeof n==='string'&&n==='Results'));
});

test('uncertain dispatch stops later edits and exposes its receipt for recovery',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];t.after(()=>{delete globalThis.editDesktop;});const m=await load();m.setAccessToken('session');const calls=[];
 globalThis.fetch=async request=>{const u=new URL(request.url);if(u.pathname==='/api/users/u')return Response.json({data:boxUser});calls.push(u.pathname);if(u.pathname==='/api/users/edit/prepare')return Response.json({data:{...receipt,id:'uncertain-op',state:'prepared',revision:'1',results:[{uuid:'u',outcome:'pending',reason:''}]}});if(u.pathname.endsWith('/execute'))throw Error('connection lost');if(u.pathname==='/api/edit-operations/uncertain-op')return Response.json({data:{...receipt,id:'uncertain-op',state:'needs_review',revision:'2',summary:{...receipt.summary,pending:0,unknown:1},results:[{uuid:'u',outcome:'unknown',reason:'remote_outcome_uncertain'}]}});throw Error('unexpected request')};
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_purge_protection',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='unchanged').props.onValueChange('protect');tree=await h.flush();tree=await blockFourK(h,tree);nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();await nodes(tree).find(n=>n.key==='apply').props.onClick();tree=await h.flush();
 assert.equal(calls.filter(p=>p==='/api/users/edit/prepare').length,1);assert.ok(nodes(tree).some(n=>typeof n==='string'&&n.includes('Not confirmed')));nodes(tree).find(n=>n.key==='details').props.onClick();tree=await h.flush();assert.ok(nodes(tree).some(n=>typeof n==='string'&&n.includes('uncertain-op')));await nodes(tree).find(n=>n.key==='refresh').props.onClick();tree=await h.flush();assert.equal(nodes(tree).find(n=>n.key==='acknowledge').props.disabled,true);
});

test('library drafts survive navigation and clearing the change removes the indicator',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];globalThis.editServers=[userServer(1,'Media','plex',['users.libraries.update'])];t.after(()=>{delete globalThis.editDesktop;delete globalThis.editServers;});const m=await load();m.setAccessToken('session');
 globalThis.fetch=async request=>{const u=new URL(request.url);if(u.pathname==='/api/users/u')return Response.json({data:{uuid:'u',user_type:'service',server_id:1,server_nickname:'Media',service_type:'plex',username:'User',allowed_library_ids:['movie'],has_all_libraries:false}});if(/^\/api\/users\/servers\/\d+\/libraries$/.test(u.pathname))return Response.json({data:[{id:11,external_id:'movie',name:'Movies'}]});throw Error('unexpected request')};
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'modify_libraries',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();const marks=()=>nodes(tree).filter(n=>n.type?.name==='ChangedMark').length;assert.equal(marks(),0);const picker=()=>nodes(tree).find(n=>n.type?.name==='LibraryAccessPicker').props;assert.deepEqual(picker().libraries,[{id:'11',name:'Movies'}]);assert.equal(picker().isSelected('11'),true);picker().onToggle('11');tree=await h.flush();assert.equal(picker().isSelected('11'),false);assert.equal(picker().changed('11'),true,'the library is marked');assert.equal(marks(),1,'its server is marked');picker().onAll();tree=await h.flush();assert.equal(picker().changed('11'),false);assert.equal(marks(),0,'restoring the library clears its marks');picker().onNone();tree=await h.flush();assert.equal(picker().isSelected('11'),false);assert.equal(marks(),1);picker().onToggle('11');tree=await h.flush();assert.equal(marks(),0);let all=nodes(tree).find(n=>n.type==='Switch'&&n.props?.id==='grant-all-1');assert.equal(all.props.checked,false);all.props.onCheckedChange(true);tree=await h.flush();assert.equal(marks(),2,'the all-libraries option and its server are marked');let nav=nodes(tree).find(n=>n.props?.['aria-label']==='Edit actions');nodes(nav).find(n=>n.type==='button'&&nodes(n).includes('Purge protection')).props.onClick();tree=await h.flush();nav=nodes(tree).find(n=>n.props?.['aria-label']==='Edit actions');assert.ok(nodes(nav).some(n=>n.props?.['aria-label']==='Library access has unsaved changes'));nodes(nav).find(n=>n.type==='button'&&nodes(n).includes('Library access')).props.onClick();tree=await h.flush();all=nodes(tree).find(n=>n.type==='Switch'&&n.props?.id==='grant-all-1');assert.equal(all.props.checked,true);all.props.onCheckedChange(false);tree=await h.flush();assert.ok(!nodes(tree).some(n=>n.props?.['aria-label']==='Library access has unsaved changes'));
});

test('an expiration date counts from the start of that day here, and only when it is new and after today',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];t.after(()=>{delete globalThis.editDesktop;});const m=await load();m.setAccessToken('session');globalThis.fetch=async()=>Response.json({data:{users:[{uuid:'u',access_expires_at:new Date(2090,0,1).toISOString()}]}});
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_expiration',selectedUserIds:new Set(['u']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 const field=()=>nodes(tree).find(n=>n.type==='Input'&&n.props.type==='date');const text=()=>nodes(tree).filter(n=>typeof n==='string').join(' ');
 const pick=async value=>{field().props.onChange({target:{value}});tree=await h.flush();return nodes(tree).find(n=>n.key==='review').props.disabled;};
 assert.equal(await pick('2090-01-01'),true,'Review stays visible but disabled');
 assert.equal(await pick('2090-01-02'),false);assert.match(text(),/Users will lose access on/);
 assert.equal(await pick('2001-01-02'),true);assert.equal(field().props.value,'2001-01-02','what was typed stays');assert.match(text(),/Choose a date after today/);assert.doesNotMatch(text(),/Users will lose access on/);
 assert.equal(await pick(''),true);assert.doesNotMatch(text(),/Choose a date after today/);
});

test('server access reviews as Disable access or Re-enable access',async t=>{environment(t);globalThis.editDesktop=true;t.after(()=>{delete globalThis.editDesktop;});globalThis.fetch=async request=>Response.json({data:new URL(request.url).pathname==='/api/users/u'?{uuid:'u',user_type:'service',display_name:'u',server_id:1,server_nickname:'Box',service_type:'jellyfin'}:{}});globalThis.editAlerts=[];const m=await load();m.setAccessToken('session');
 for(const [choice,label] of [['disable','Disable access'],['enable','Re-enable access']]){
  const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_server_access',selectedUserIds:new Set(['u']),onClose(){}});let tree=await h.flush();
  assert.ok(nodes(tree).some(n=>n.type==='h4'&&nodes(n).includes('Server access')),'settings panel heading');
  nodes(tree).find(n=>n.type==='Select'&&n.props?.value==='unchanged').props.onValueChange(choice);tree=await h.flush();
  assert.ok(nodes(tree).some(n=>n.props?.['aria-label']==='Server access has unsaved changes'));
  nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();
  const text=nodes(tree).filter(n=>typeof n==='string').join(' ');assert.match(text,new RegExp(label));
  h.cleanup();
 }
});

// Features: one card per server with the switches its service can change. A
// Mixed switch left alone sends nothing; taking someone out of Plex Home warns.
test('features cards send only the switches that changed, per server',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];globalThis.editServers=[userServer(1,'One','plex',['users.downloads.update','users.live_tv.update','users.plex_home.update']),userServer(2,'Two','jellyfin',['users.downloads.update','users.live_tv.update']),userServer(3,'Three','komga',[])];t.after(()=>{delete globalThis.editDesktop;delete globalThis.editServers;});const m=await load();m.setAccessToken('session');
 const people={a:{...boxUser,uuid:'a',allow_downloads:true},b:{...boxUser,uuid:'b',display_name:'b',allow_downloads:false},p:{uuid:'p',user_type:'service',display_name:'p',server_id:2,server_nickname:'Plex++',service_type:'plex',allow_downloads:false,allow_live_tv:false,plex_home:true,allow_4k_transcode:true},k:{uuid:'k',user_type:'service',display_name:'k',server_id:3,server_nickname:'Comics',service_type:'komga'}};
 const prepared=[];globalThis.fetch=async request=>{const u=new URL(request.url);const who=u.pathname.match(/^\/api\/users\/(a|b|p|k)$/);if(who)return Response.json({data:people[who[1]]});if(u.pathname==='/api/users/edit/prepare'){const body=await request.json();prepared.push([body.operation,body.user_uuids]);return Response.json({data:{...receipt,id:'op'+prepared.length,state:'prepared',revision:'1',action:body.operation.action,results:[]}});}if(u.pathname.startsWith('/api/edit-operations/'))return Response.json({data:{...receipt,id:u.pathname.split('/')[3],state:'completed',revision:'2',summary:{updated:1,deleted:0,unchanged:0,skipped:0,failed:0,unknown:0,pending:0},results:[{uuid:'p',outcome:'updated',reason:'SETTINGS_VERIFIED'}]}});return Response.json({data:{}});};
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'manage_features',selectedUserIds:new Set(['a','b','p','k']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 const words=()=>nodes(tree).filter(n=>typeof n==='string').join(' ');const switches=()=>nodes(tree).filter(n=>n.type==='Switch').map(n=>n.props.id);
 assert.ok(nodes(nodes(tree).find(n=>n.props?.['aria-label']==='Edit actions')).filter(n=>n.type==='button').every(b=>!nodes(b).includes('4K transcoding')),'4K transcoding lives in Features');
 assert.deepEqual(switches(),['feature-1-allow_downloads','feature-1-allow_live_tv','feature-1-allow_4k_transcode','feature-2-allow_downloads','feature-2-allow_live_tv','feature-2-plex_home','feature-2-allow_4k_transcode'],'Komga has none');
 assert.match(words(),/Mixed/);
 const flip=(id,value)=>nodes(tree).find(n=>n.type==='Switch'&&n.props.id===id).props.onCheckedChange(value);
 flip('feature-2-plex_home',false);tree=await h.flush();assert.match(words(),/Home profile and PIN go/);
 flip('feature-2-allow_live_tv',true);tree=await h.flush();
 nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();
 assert.equal(words().match(/Plex\+\+/g).length,1,'both Plex++ changes share one card');assert.equal(words().match(/Who/g).length,1,'the same account is listed once');assert.match(words(),/Live TV Off On/);assert.match(words(),/Plex Home On Off/);assert.match(words(),/Take them out of Plex Home/);
 await nodes(tree).find(n=>n.key==='apply').props.onClick();tree=await h.flush();
 assert.deepEqual(prepared[0],[{action:'update_features',allow_live_tv:true},['p']],'the Mixed Box switch was left alone');
 assert.deepEqual(prepared[1]?.[0],{action:'set_plex_home',plex_home:false});
 assert.match(words(),/All changes are done/);assert.equal(words().match(/Plex\+\+/g).length,1,'one card for Plex++');assert.equal(words().match(/Who/g).length,1,'the account is listed once');assert.doesNotMatch(words(),/Changed/);
});

test('library access reviews only the servers that were changed',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];globalThis.editServers=[userServer(1,'Media','plex',['users.libraries.update']),userServer(2,'Other','plex',['users.libraries.update'])];t.after(()=>{delete globalThis.editDesktop;delete globalThis.editServers;});const m=await load();m.setAccessToken('session');
 const people={u:{uuid:'u',user_type:'service',server_id:1,server_nickname:'Media',service_type:'plex',username:'User',allowed_library_ids:['movie'],has_all_libraries:false},v:{uuid:'v',user_type:'service',server_id:2,server_nickname:'Other',service_type:'plex',username:'Viewer',allowed_library_ids:['movie'],has_all_libraries:false}};
 globalThis.fetch=async request=>{const u=new URL(request.url);const who=u.pathname.match(/^\/api\/users\/(u|v)$/);if(who)return Response.json({data:people[who[1]]});if(/^\/api\/users\/servers\/\d+\/libraries$/.test(u.pathname))return Response.json({data:[{id:11,external_id:'movie',name:'Movies'}]});throw Error('unexpected request')};
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'modify_libraries',selectedUserIds:new Set(['u','v']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 nodes(tree).find(n=>n.type==='Switch'&&n.props?.id==='grant-all-1').props.onCheckedChange(true);tree=await h.flush();
 nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();
 const words=nodes(tree).filter(n=>typeof n==='string').join(' ');
 assert.match(words,/Media/);assert.doesNotMatch(words,/Other/,'an untouched server is not sent again');assert.match(words,/1 change\b/);
});

test('a library only some accounts hold is left with them when another library is removed',async t=>{environment(t);globalThis.editDesktop=true;globalThis.editAlerts=[];globalThis.editServers=[userServer(1,'Media','plex',['users.libraries.update'])];t.after(()=>{delete globalThis.editDesktop;delete globalThis.editServers;});const m=await load();m.setAccessToken('session');
 const people={u:{uuid:'u',user_type:'service',server_id:1,server_nickname:'Media',service_type:'plex',username:'User',allowed_library_ids:['movie','show'],has_all_libraries:false},v:{uuid:'v',user_type:'service',server_id:1,server_nickname:'Media',service_type:'plex',username:'Viewer',allowed_library_ids:['movie'],has_all_libraries:false}};
 const prepared=[];globalThis.fetch=async request=>{const u=new URL(request.url);const who=u.pathname.match(/^\/api\/users\/(u|v)$/);if(who)return Response.json({data:people[who[1]]});if(/^\/api\/users\/servers\/\d+\/libraries$/.test(u.pathname))return Response.json({data:[{id:11,external_id:'movie',name:'Movies'},{id:12,external_id:'show',name:'Shows'}]});if(u.pathname==='/api/users/edit/prepare'){const body=await request.json();prepared.push(body.operation);return Response.json({data:{...receipt,id:'op'+prepared.length,state:'prepared',revision:'1',action:'update_libraries',results:[]}});}if(u.pathname.startsWith('/api/edit-operations/'))return Response.json({data:{...receipt,id:u.pathname.split('/')[3],state:'completed',revision:'2',results:[]}});throw Error('unexpected request '+u.pathname)};
 const h=harness(m.EditUsersModal,{isOpen:true,initialAction:'modify_libraries',selectedUserIds:new Set(['u','v']),onClose(){}});t.after(()=>h.cleanup());let tree=await h.flush();
 const picker=()=>nodes(tree).find(n=>n.type?.name==='LibraryAccessPicker').props;
 assert.equal(picker().isSelected('11'),true);assert.equal(picker().isMixed('12'),true,'Shows is held by only one of them');
 picker().onToggle('11');tree=await h.flush();
 nodes(tree).find(n=>n.key==='review').props.onClick();tree=await h.flush();
 const words=nodes(tree).filter(n=>typeof n==='string'||typeof n==='number').join(' ').replace(/\s+/g,' ');
 assert.match(words,/− Movies/);assert.match(words,/Shows · 1/,'Shows is kept for the one who has it');assert.doesNotMatch(words,/lose access to every library/);
 await nodes(tree).find(n=>n.key==='apply').props.onClick();tree=await h.flush();
 assert.deepEqual(prepared,[{action:'update_libraries',add_library_ids:[],remove_library_ids:['movie']}],'only the removal is sent');
});

test('Ignore reviews a server lock without a saved browser receipt and never repeats the edit', async t => {
 environment(t);
 globalThis.editDesktop = true;
 globalThis.editAlerts = [];
 t.after(() => { delete globalThis.editDesktop; });
 const m = await load();
 m.setAccessToken('session');
 const writes = [];
 const pending = {...receipt, state:'needs_review', summary:{...receipt.summary, pending:0, unknown:1},
   results:[{uuid:'u', outcome:'unknown', reason:'remote_outcome_uncertain'}]};
 globalThis.fetch = async request => {
   const path = new URL(request.url).pathname;
   if (request.method === 'POST') writes.push([path, await request.json()]);
   if (path === '/api/users/edit/review') return Response.json({data:{operation_ids:['good']}});
   if (path === '/api/users/u') return Response.json({data:boxUser});
   if (path === '/api/edit-operations/good') return Response.json({data:pending});
   if (path === '/api/edit-operations/good/ignore') return Response.json({data:{
     ...pending,state:'completed',revision:'2',summary:{...receipt.summary,pending:0,skipped:1},
     results:[{uuid:'u',outcome:'skipped',reason:'ignored_unconfirmed'}]}});
   throw Error(path);
 };
 const h = harness(m.EditUsersModal,{isOpen:true,selectedUserIds:new Set(['u']),onClose(){}});
 t.after(()=>h.cleanup());
 let tree = await h.flush();
 const button = key => nodes(tree).find(n => n.key === key);
 assert.equal(button('acknowledge').props.disabled,true);
 button('ignore').props.onClick();
 tree = await h.flush();
 button('cancel-ignore').props.onClick();
 tree = await h.flush();
 assert.equal(writes.length,0);
 button('ignore').props.onClick();
 tree = await h.flush();
 button('confirm-ignore').props.onClick();
 tree = await h.flush();
 assert.deepEqual(writes,[['/api/edit-operations/good/ignore',{revision:'1',acknowledge_uncertainty:true}]]);
 assert.equal(button('acknowledge').props.disabled,false);
 assert.equal(button('ignore'),undefined);
});
