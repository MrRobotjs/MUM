import {useSyncExternalStore} from 'react';
import {useAuth} from '../contexts/AuthContext';
import {getAccessToken,getAuthSnapshot,subscribeToAuthStore} from '../store/authStore';
import {parseBadgeFilter} from '../lib/serviceBadges';
import {parsePersonServers} from '../lib/personServers';
import type {UserRow} from '../lib/userRow';
import useSWR from 'swr';
import { requestJson } from '../util/apiClient';

type UsersFilters = {
  search?: string;
  userType?: string;
  /** MUM accounts with a MUM username, or that sign in through a server only. */
  accountType?: string;
  /** MUM accounts that have signed in to MUM ("true") or never have. */
  signedIn?: string;
  /** MUM accounts with Discord linked, or not linked. */
  discord?: string;
  role?: string;
  /** A service's badge, as "service.badge". */
  badge?: string;
  serverId?: string;
  sort?: string;
  /** One card per person, with their server accounts inside. */
  people?: boolean;
  /** Only the server accounts this MUM account owns. */
  linkedTo?: string;
  page?: number;
  pageSize?: number;
};

type UsersResponse = {
  data: UserRow[];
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
  if (filters.accountType) params.set('account_type', filters.accountType);
  if (filters.signedIn) params.set('signed_in', filters.signedIn);
  if (filters.discord) params.set('discord', filters.discord);
  if(filters.role&&/^[A-Za-z0-9_-]{1,128}$/.test(filters.role))params.set('role_id',filters.role);
  if(filters.badge&&parseBadgeFilter(filters.badge))params.set('badge',filters.badge);
  if (filters.serverId && filters.serverId !== 'all') params.set('server_id', filters.serverId);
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
