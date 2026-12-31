import useSWR from 'swr';
import type { InviteRow } from '../components/invites/InvitesTable';
import { fetchInvitationCatalog, filterInvitations, invitationRow, INVITATIONS_CACHE_KEY, type InvitationCatalog, type InviteFilter } from '../lib/invitations';

const NO_SERVERS: InvitationCatalog['servers'] = [];

type InviteFilters = { show: InviteFilter; page?: number; pageSize?: number; search?: string };
export const useInvites = (filters: InviteFilters) => {
  const { data, error, isLoading, mutate } = useSWR(INVITATIONS_CACHE_KEY, fetchInvitationCatalog, { revalidateOnFocus: false });
  const result = data ? filterInvitations(data, filters) : { invites: [] as InviteRow[], pagination: undefined, counts: undefined };
  // Any invite, also one the filters leave out.
  const findInvite = (id: number) => {
    const record = data?.records.find(one => one.id === id);
    return data && record ? invitationRow(record, data) : undefined;
  };
  return { ...result, findInvite, servers: data?.servers ?? NO_SERVERS, loading: isLoading, error, refresh: mutate };
};
