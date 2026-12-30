import {requestJson} from '../util/apiClient';
import {getAccessToken} from '../store/authStore';
export const NOTIFICATION_TYPES=['SERVER_NOT_SYNCED','ACCOUNT_EXPIRED','SERVICE_EXPIRED','ADMIN_ACCESS_STARTED','REQUEST_PENDING','REQUEST_FAILED','REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE','ISSUE_OPENED','ISSUE_REPLY','ISSUE_UPDATED','SUBSCRIPTION_STARTED','SUBSCRIPTION_ENDING','SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED','SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_PAYMENT_PROBLEM','SERVER_DOWN','SERVER_UP','INVITATION_USED','AUTHENTICATOR_ON','AUTHENTICATOR_OFF','AUTHENTICATOR_REMOVED','RECOVERY_CODE_USED','RECOVERY_CODES_MADE','WRONG_SIGN_IN_CODES','BACKUP_FAILED'] as const;
const MEDIA_TYPES=['movie','tv','album'] as const,ISSUE_STATUSES=['open','fixed','not_planned','duplicate'] as const;
type NoticeMediaType=typeof MEDIA_TYPES[number];type NoticeIssueStatus=typeof ISSUE_STATUSES[number];
/** What can be done with notices: named ones, or every one that applies. */
export type NotificationOperation='read'|'read_all'|'dismiss'|'dismiss_all'|'restore';
const OPERATIONS:readonly NotificationOperation[]=['read','read_all','dismiss','dismiss_all','restore'];
// link is the page a request or issue notice opens: Requests, the title's or album's page, or the issue's thread. One about a member opens Subscriptions, one about an unfinished sign-up or a used invitation Invites, one about a server Servers, one about your own plan your Subscription page, and one about your authenticator app your Credentials.
export type Notification={id:number;timestamp:string;notification_type:typeof NOTIFICATION_TYPES[number];title:string;message:string;read:boolean;resolved:boolean;link?:string;poster_url?:string;media_type?:NoticeMediaType;issue_status?:NoticeIssueStatus};
export const OWN_SUBSCRIPTION_LINK='/account?tab=subscription';
export const OWN_CREDENTIALS_LINK='/account?tab=credentials';
const link=(v:unknown)=>v===undefined||v===OWN_SUBSCRIPTION_LINK||v===OWN_CREDENTIALS_LINK||typeof v==='string'&&/^\/(requests|admin\/requests|admin\/(subscriptions|invites|servers)|discover\/(movie|tv)\/[1-9][0-9]{0,9}|discover\/music\/[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}|issues\/[1-9][0-9]{0,15})$/.test(v);
export type NotificationSnapshot={actor_uuid:string;content_revision:number;inbox_revision:number;notifications:Notification[];total:number;unread_count:number};
const integer=(v:unknown):v is number=>Number.isSafeInteger(v)&&Number(v)>0;
export const NOTIFICATIONS_EVENT='mum:notifications-changed';
function refresh(actor:string){try{if(typeof window!=='undefined'&&window.dispatchEvent)window.dispatchEvent(new CustomEvent(NOTIFICATIONS_EVENT,{detail:{actor_uuid:actor}}));}catch{/* Read invalidation is optional. */}}
export async function fetchNotifications(actor:string,signal?:AbortSignal):Promise<NotificationSnapshot>{
 const token=getAccessToken(),items:Notification[]=[];let after:number|null=null,base:NotificationSnapshot|null=null;
 for(let page=0;page<100;page++){
  const{data:p}=await requestJson<{data:NotificationSnapshot&{next_after:number|null}}>(`/api/notifications${after===null?'':`?after=${after}`}`,{retryAuthentication:false,signal});
  if(!token||token!==getAccessToken()||signal?.aborted||!p||p.actor_uuid!==actor||!integer(p.content_revision)||!integer(p.inbox_revision)||!Number.isSafeInteger(p.total)||p.total<0||p.total>10000||!Number.isSafeInteger(p.unread_count)||p.unread_count<0||p.unread_count>p.total||!Array.isArray(p.notifications)||p.notifications.length>100||p.next_after!==null&&!integer(p.next_after)||base&&(p.content_revision!==base.content_revision||p.inbox_revision!==base.inbox_revision||p.total!==base.total||p.unread_count!==base.unread_count))throw Error('Notification inbox changed or is incomplete. Refresh.');
  base={actor_uuid:actor,content_revision:p.content_revision,inbox_revision:p.inbox_revision,total:p.total,unread_count:p.unread_count,notifications:items};
  for(const n of p.notifications){if(!n||!integer(n.id)||items.length&&n.id>=items[items.length-1].id||after!==null&&n.id>=after||typeof n.timestamp!=='string'||!Number.isFinite(Date.parse(n.timestamp))||!NOTIFICATION_TYPES.includes(n.notification_type)||!link(n.link)||typeof n.title!=='string'||n.title.length>255||typeof n.message!=='string'||n.message.length>4096||typeof n.read!=='boolean'||typeof n.resolved!=='boolean'||n.resolved&&!n.read||n.poster_url!==undefined&&!(typeof n.poster_url==='string'&&n.poster_url.startsWith('/api/discover/images?'))||n.media_type!==undefined&&!MEDIA_TYPES.includes(n.media_type)||n.issue_status!==undefined&&!ISSUE_STATUSES.includes(n.issue_status))throw Error('Invalid notification record');items.push({id:n.id,timestamp:n.timestamp,notification_type:n.notification_type,title:n.title,message:n.message,read:n.read,resolved:n.resolved,...(n.link?{link:n.link}:{}),...(n.poster_url?{poster_url:n.poster_url}:{}),...(n.media_type?{media_type:n.media_type}:{}),...(n.issue_status?{issue_status:n.issue_status}:{})});}
  if(p.next_after===null){if(items.length!==p.total||items.filter(n=>!n.read).length!==p.unread_count)throw Error('Incomplete notification inbox');return base;}
  if(p.notifications.length!==100||p.next_after!==p.notifications[99].id)throw Error('Invalid notification cursor');after=p.next_after;
 }
 throw Error('Notification inbox exceeds its complete-read limit');
}
const pending=new Set<string>();
export async function changeNotifications(base:NotificationSnapshot,operation:NotificationOperation,ids:number[]=[]){
 const all=operation==='read_all'||operation==='dismiss_all',most=operation==='restore'?10000:100;
 if(!OPERATIONS.includes(operation)||!integer(base.content_revision)||!integer(base.inbox_revision)||all&&(ids.length!==0||!(operation==='read_all'?base.unread_count:base.total))||!all&&(!ids.length||ids.length>most||new Set(ids).size!==ids.length||ids.some(id=>!integer(id)||operation!=='restore'&&!base.notifications.some(n=>n.id===id&&(operation==='dismiss'||!n.read)))))throw Error('Refresh the exact notification targets first.');
 if(pending.has(base.actor_uuid))throw Error('A notification change is pending.');pending.add(base.actor_uuid);
 const token=getAccessToken(),abort=new AbortController(),timer=setTimeout(()=>abort.abort(),15000),selected=[...ids];
 try{
  const fresh=await fetchNotifications(base.actor_uuid,abort.signal);
  if(fresh.content_revision!==base.content_revision||fresh.inbox_revision!==base.inbox_revision||token!==getAccessToken())throw Error('Inbox changed');
  const expected=all?base.notifications.filter(n=>operation==='dismiss_all'||!n.read).map(n=>n.id).sort((a,b)=>a-b):selected;
  const{data:r}=await requestJson<{data:{actor_uuid:string;content_revision:number;inbox_revision:number;operation:string;notification_ids:number[]}}>('/api/notifications/state',{method:'POST',retryAuthentication:false,signal:abort.signal,body:JSON.stringify({expected_actor_uuid:base.actor_uuid,content_revision:base.content_revision,inbox_revision:base.inbox_revision,operation,notification_ids:selected})});
  if(token!==getAccessToken()||abort.signal.aborted||r?.actor_uuid!==base.actor_uuid||r.content_revision!==base.content_revision||!integer(r.inbox_revision)||r.inbox_revision<=base.inbox_revision||r.operation!==operation||!Array.isArray(r.notification_ids)||r.notification_ids.length!==expected.length||r.notification_ids.some((id,i)=>id!==expected[i]))throw Error('Unconfirmed inbox outcome');
  refresh(base.actor_uuid);return r;
 }catch{if(token===getAccessToken())refresh(base.actor_uuid);throw Error('Notification change could not be confirmed. Refresh and inspect the inbox before another attempt. No request was replayed.');}
 finally{clearTimeout(timer);pending.delete(base.actor_uuid);}
}
