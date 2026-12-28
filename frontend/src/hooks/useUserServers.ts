import useSWR from 'swr';
import { useAuth } from '../contexts/AuthContext';
import { fetchUserServers, type UserServer } from '../lib/userServers';

const none: readonly UserServer[] = [];

/** The media servers as the Users screens show them, for everyone who sees users. */
export function useUserServers() {
  const { user, hasPermission } = useAuth();
  const { data, error, isLoading } = useSWR(hasPermission('view_users') ? ['/api/users/servers', user?.uuid] : null, fetchUserServers, { revalidateOnFocus: false });
  return { servers: data ?? none, loading: isLoading, error: error as Error | undefined };
}
