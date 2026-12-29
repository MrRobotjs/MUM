import {validSavedExpiry} from './humanExpiry';
import {isServiceType} from '../config/serviceTypes';
import {requestJson} from '../util/apiClient';
import {getAccessToken} from '../store/authStore';
import {parseAccountBadges,type AccountBadge} from './serviceBadges';
import {parseAccountRoles,type AccountRole} from './accountRoles';
export type ProfileCapabilities={resetPassword:false;editSettings:false;manageLinks:false};
export type UserDetail = Partial<import('./avatarCharacters').AvatarChoice> & {
  uuid: string;
  username?: string | null;
  display_name?: string | null;
  email?: string | null;
  user_type: string;
  local_username?: string | null;
  external_username?: string | null;
  external_email?: string | null;
  external_user_id?: string | null;
  external_user_alt_id?: string | null;
  created_at?: string | null;
  /** When the MUM account last signed in (a server account: its owner). */
  last_login_at: string | null;
  service_join_date?: string | null;
  access_expires_at?: string | null;
  is_active: boolean;
  notes?: string | null;
  avatar_url?: string | null;
  discord_avatar_url?: string | null;
  discord_username?: string | null;
  discord_user_id?: string | null;
  discord_email?: string | null;
  service_type?: string | null;
  server_id: number | null;
  service_types: string[];
  linked_service_count: number;
  server_nickname?: string | null;
  server_names: string[];
  linked_local_user?: {
    uuid: string;
    username?: string | null;
    display_name?: string | null;
    email?: string | null;
  } | null;
  libraries: string[];
  has_all_libraries: boolean;
  library_policy_known: boolean;
  allow_4k_transcode: boolean | null;
  is_purge_whitelisted: boolean | null;
  /** A server account whose access MUM disabled: disabled, re-invited and waiting (reenable_pending), or needing review. */
  access_state?: AccessState | null;
  is_discord_bot_whitelisted: boolean | null;
  is_home_user: boolean | null;
  shares_back: boolean | null;
  /** Their roles, highest first. */
  roles: AccountRole[];
  /** They hold an administrator role that starts working once they set a MUM password. */
  admin_access_waiting: boolean;
  /** Badges their servers report. */
  badges: AccountBadge[];
  service_accounts?: Array<{
    uuid: string;
    service_type?: string | null;
    server_name?: string | null;
    external_username?: string | null;
    external_email?: string | null;
    linked_at?: string | null;
  }>;
  capabilities: ProfileCapabilities;
};

export type AccessState='disabled'|'reenable_pending'|'review';
export const accessState=(v:unknown):AccessState|null=>v===undefined||v===null?null:v==='disabled'||v==='reenable_pending'||v==='review'?v:(()=>{throw Error('Invalid access state');})();
const uuid=(v:unknown):v is string=>typeof v==='string'&&/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(v);
const text=(v:unknown,max=1024):v is string=>typeof v==='string'&&v.length<=max&&!/[\u0000-\u001f\u007f]/.test(v);
const positive=(v:unknown):v is number=>Number.isSafeInteger(v)&&Number(v)>0;
const strings=(v:unknown):v is string[]=>Array.isArray(v)&&v.length<=10000&&v.every(x=>text(x,1024))&&new Set(v).size===v.length;
export async function fetchProfileMetadata(actor:string,target:string,signal?:AbortSignal):Promise<UserDetail>{
 if(!uuid(actor)||!uuid(target)||signal?.aborted)throw Error('Invalid profile selection');
 const token=getAccessToken(),abort=new AbortController(),timer=setTimeout(()=>abort.abort(),15000),cancel=()=>abort.abort();signal?.addEventListener('abort',cancel,{once:true});
 try{
  const {data:p}=await requestJson<{data:Record<string,unknown>}>(`/api/users/${target}`,{retryAuthentication:false,signal:abort.signal});
  if(!token||token!==getAccessToken()||abort.signal.aborted||!p||p.uuid!==target||!positive(p.id)||(typeof p.user_type!=='string'||!['owner','local','service'].includes(p.user_type))||!text(p.username,255)||!text(p.display_name,255)||p.email!==null&&!text(p.email,320)||typeof p.is_active!=='boolean'||typeof p.created_at!=='string'||!Number.isFinite(Date.parse(p.created_at))||(typeof p.notes!=='string'||p.notes.length>16384||/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/.test(p.notes))||!text(p.server_nickname,255)||typeof p.service_type!=='string'||!Number.isSafeInteger(p.linked_service_count)||Number(p.linked_service_count)<0||!strings(p.libraries)||typeof p.has_all_libraries!=='boolean'||typeof p.library_policy_known!=='boolean')throw Error('Invalid profile metadata');
  const service=p.user_type==='service';
  // Human rows carry local account expiry; service rows carry their own service expiry.
  if(!validSavedExpiry(p.access_expires_at))throw Error('Invalid account expiry');
  if(!(p.mum_last_login_at===null||typeof p.mum_last_login_at==='string'&&Number.isFinite(Date.parse(p.mum_last_login_at))))throw Error('Invalid last sign-in');
  // 4K transcoding policy: Plex, Jellyfin and Emby server accounts only.
  if(!(p.allow_4k_transcode===null||service&&typeof p.allow_4k_transcode==='boolean'))throw Error('Invalid 4K transcoding policy');
  if(!(service?typeof p.is_purge_whitelisted==='boolean':p.is_purge_whitelisted===null))throw Error('Invalid purge protection');
  if(service?(!positive(p.server_id)||!isServiceType(p.service_type)):p.server_id!==null||p.service_type!=='')throw Error('Invalid profile service identity');
  // A server account's IDs on its media server (the alternate one is Plex's plex.tv account UUID).
  const externalId=(v:unknown)=>v===null||v===undefined?null:service&&text(v,255)&&v?v:(()=>{throw Error('Invalid service account ID');})();
  const externalUserId=externalId(p.external_user_id),externalUserAltId=externalId(p.external_user_alt_id);
  // The account's picture: only MUM's signed avatar link, as on the users list.
  if(!(p.avatar_url===undefined||p.avatar_url===null||typeof p.avatar_url==='string'&&p.avatar_url.length<=2048&&/^\/api\/user-avatars\/[1-9][0-9]*\?[^#\s]+$/.test(p.avatar_url)))throw Error('Invalid profile picture');
  // User and admin roles both carry their display settings (name, colour, icon, style).
  let parent:UserDetail['linked_local_user']=null;
  if(p.linked_local_user!==null){const q=p.linked_local_user as Record<string,unknown>;if(!service||!q||!uuid(q.uuid)||!text(q.username,255)||!text(q.display_name,255))throw Error('Invalid primary account');parent={uuid:q.uuid,username:q.username,display_name:q.display_name};}
  return {avatar_character:typeof p.avatar_character==='number'?p.avatar_character:undefined,avatar_color:typeof p.avatar_color==='string'?p.avatar_color:undefined,uuid:target,user_type:p.user_type as string,username:p.username||null,display_name:p.display_name||null,email:p.email||null,is_active:p.is_active,created_at:p.created_at,notes:p.notes,
   local_username:service?null:p.username||null,external_username:service?p.username||null:null,external_email:service?p.email||null:null,external_user_id:externalUserId,external_user_alt_id:externalUserAltId,avatar_url:(p.avatar_url as string|null|undefined)??null,service_type:service?p.service_type:null,server_id:service?p.server_id as number:null,server_nickname:service?p.server_nickname:null,service_types:service?[p.service_type]:[],server_names:service&&p.server_nickname?[p.server_nickname]:[],linked_local_user:parent,libraries:p.libraries,has_all_libraries:p.has_all_libraries,library_policy_known:p.library_policy_known,
   linked_service_count:p.linked_service_count as number,roles:parseAccountRoles(p.roles),admin_access_waiting:p.admin_access_waiting===true,badges:parseAccountBadges(p.badges),
   allow_4k_transcode:p.allow_4k_transcode as boolean|null,is_purge_whitelisted:p.is_purge_whitelisted as boolean|null,access_state:service?accessState(p.access_state):null,is_discord_bot_whitelisted:null,is_home_user:null,shares_back:null,
   last_login_at:p.mum_last_login_at,access_expires_at:p.access_expires_at,capabilities:{resetPassword:false,editSettings:false,manageLinks:false}};
 }finally{clearTimeout(timer);signal?.removeEventListener('abort',cancel);}
}

