import useSWR from 'swr';
import { fetchInvitationCatalog, filterInvitations, INVITATIONS_CACHE_KEY, type InvitationCatalog } from '../lib/invitations';

const NO_SERVERS: InvitationCatalog['servers'] = [];

type InviteFilters = { status?: string; page?: number; pageSize?: number; search?: string; serverId?: number };
export const useInvites = (filters: InviteFilters = {}) => {
  const { data, error, isLoading, mutate } = useSWR(INVITATIONS_CACHE_KEY, fetchInvitationCatalog, { revalidateOnFocus: false });
  const result = data ? filterInvitations(data, filters) : { invites: [], pagination: undefined };
  return { ...result, servers: data?.servers ?? NO_SERVERS, loading: isLoading, error, refresh: mutate };
};
