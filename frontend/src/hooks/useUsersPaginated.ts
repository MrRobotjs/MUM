import type { HistoryService } from '../lib/playHistory';
import {useSyncExternalStore} from 'react';
import {useAuth} from '../contexts/AuthContext';
import {getAccessToken,getAuthSnapshot,subscribeToAuthStore} from '../store/authStore';
import type {AccountRole} from '../lib/accountRoles';
import {parseBadgeFilter,type AccountBadge} from '../lib/serviceBadges';
import {parsePersonServers,type PersonServer} from '../lib/personServers';
import useSWR from 'swr';
import { requestJson } from '../util/apiClient';

type UsersFilters = {
  search?: string;
  userType?: string;
  role?: string;
  /** A service's badge, as "service.badge". */
  badge?: string;
  serverId?: string;
  filterType?: string;
  sort?: string;
  /** One card per person, with their server accounts inside. */
  people?: boolean;
  /** Only the server accounts this MUM account owns. */
  linkedTo?: string;
  page?: number;
  pageSize?: number;
};

type UsersResponse = {
  data: Array<{
    uuid: string;
    server_id?: number;
    username?: string;
    email?: string;
    external_email?: string;
    user_type: string;
    display_name?: string;
    avatar_character?: number;
    avatar_color?: string;
    avatar_url?: string | null;
    created_at?: string;
    last_streamed_at?: string | null;
    last_streamed_source?: 'mum' | HistoryService | null;
    service_join_date?: string | null;
    last_login_at?: string;
    last_platform?: string | null;
    last_player?: string | null;
    last_known_ip?: string | null;
    total_plays?: number;
    total_duration?: number;
    last_played?: {
      media_title?: string | null;
      original_media_title?: string | null;
      media_type?: string | null;
      grandparent_title?: string | null;
      parent_title?: string | null;
      rating_key?: string | null;
      server_id?: number | null;
      thumb_url?: string | null;
      started_at?: string | null;
    } | null;
    is_active: boolean;
    access_state?: import('../lib/profileMetadata').AccessState | null;
    /** Their roles, highest first. */
    roles: AccountRole[];
    badges?: AccountBadge[];
    linked_service_count: number;
    service_type?: string;
    server_nickname?: string;
    libraries?: string[];
    has_all_libraries?: boolean;
    library_policy_known: boolean;
    access_expires_at?: string | null;
    linked_local_user?: {
      uuid: string;
      username?: string | null;
      display_name?: string | null;
    } | null;
    /** When the MUM account (a server account's owner) last signed in. */
    mum_last_login_at?: string | null;
    /** The owner's other server accounts. */
    linked_accounts?: Array<{
      uuid: string;
      service_type: string;
      server_nickname: string;
      username: string;
    }>;
    notes?: string | null;
    /** A person's server accounts (people view only). */
    servers?: PersonServer[];
    /** Removed from every server they were on (people view only). */
    no_server_access?: boolean;
  }>;
  meta: {
    pagination: {
      page: number;
      page_size: number;
      total_items: number;
      total_pages: number;
    };
  };
};

export const useUsersPaginated = (filters: UsersFilters = {}) => {
  const page = filters.page || 1;
  const pageSize = filters.pageSize || 50;

  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize)
  });

  if (filters.search) params.set('search', filters.search);
  if (filters.userType) params.set('user_type', filters.userType);
  if(filters.role&&/^[A-Za-z0-9_-]{1,128}$/.test(filters.role))params.set('role_id',filters.role);
  if(filters.badge&&parseBadgeFilter(filters.badge))params.set('badge',filters.badge);
  // Include extended filters supported by our v2 implementation
  if (filters.serverId && filters.serverId !== 'all') params.set('server_id', filters.serverId);
  if (filters.filterType) params.set('filter_type', filters.filterType);
  if (filters.sort) params.set('sort', filters.sort);
  if (filters.people) params.set('people', 'true');
  if (filters.linkedTo && /^[A-Za-z0-9-]{1,64}$/.test(filters.linkedTo)) params.set('linked_to', filters.linkedTo);

  const url=`/api/users?${params.toString()}`;
  const {user,hasPermission}=useAuth();
  const session=useSyncExternalStore(subscribeToAuthStore,getAuthSnapshot),token=session.accessToken;
  const actor=hasPermission('view_users')&&token?user?.uuid:undefined;
  const state=useSWR(actor?[url,actor,token]:null,async()=>{
    if(token!==getAccessToken())throw Error('Session changed. Refresh users.');
    const abort=new AbortController(),timer=setTimeout(()=>abort.abort(),15000);
    try{
      const result=await requestJson<UsersResponse>(url,{signal:abort.signal,retryAuthentication:false});
      // In the people view a person matches the server filter through one of their servers.
      const onServer=(u:UsersResponse['data'][number])=>String(u.server_id)===filters.serverId||Boolean(filters.people&&u.servers?.some(s=>String(s.server_id)===filters.serverId));
      if(token!==getAccessToken()||!Array.isArray(result?.data)||result.data.some(u=>!u||typeof u.uuid!=='string')||!result.meta?.pagination)throw Error('Invalid user selection. Refresh.');
      for(const u of result.data)if(u.servers!==undefined)u.servers=parsePersonServers(u.servers);
      if(filters.serverId&&filters.serverId!=='all'&&result.data.some(u=>!onServer(u)))throw Error('Invalid user selection. Refresh.');
      return result;
    }finally{clearTimeout(timer);}
  },{revalidateOnFocus:false,keepPreviousData:false,shouldRetryOnError:false});
  return {users:actor&&!state.error?state.data?.data??[]:[],pagination:actor&&!state.error?state.data?.meta.pagination:undefined,error:state.error,loading:state.isLoading,mutate:state.mutate};
};
