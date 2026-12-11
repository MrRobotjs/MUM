import {requestJson} from '../util/apiClient';

// A MUM account to choose as the owner of a server account.
export type MUMAccountOption = {
  uuid: string;
  displayName: string;
  username: string | null;
  email: string | null;
  avatarUrl: string | null;
  userType: 'local' | 'owner';
};

type UserRow = {
  uuid: string;
  display_name?: string | null;
  username?: string | null;
  email?: string | null;
  external_email?: string | null;
  avatar_url?: string | null;
  user_type: string;
};
type UserListResponse = {meta: {pagination: {total_pages: number}}; data: UserRow[]};

const displayName = (row: UserRow) => row.display_name || row.username || row.email || row.external_email || 'Unknown user';

// Every MUM account (local accounts and the owner), sorted by name.
export async function fetchMUMAccounts(): Promise<MUMAccountOption[]> {
  const readAll = async (kind: 'local' | 'owner') => {
    const rows: UserRow[] = [];
    for (let page = 1; ; page++) {
      const response = await requestJson<UserListResponse>(`/api/users?user_type=${kind}&page=${page}&page_size=100&sort=username_asc`, {retryAuthentication: false});
      const pages = response?.meta?.pagination?.total_pages;
      if (!Array.isArray(response?.data) || !Number.isSafeInteger(pages) || pages < 0) throw Error('Invalid local account catalogue. Refresh.');
      rows.push(...response.data);
      if (page >= pages) return rows;
    }
  };
  const [locals, owners] = await Promise.all([readAll('local'), readAll('owner')]);
  const unique = new Map<string, MUMAccountOption>();
  for (const row of [...locals, ...owners]) {
    unique.set(row.uuid, {
      uuid: row.uuid,
      displayName: displayName(row),
      username: row.username ?? null,
      email: row.email ?? row.external_email ?? null,
      avatarUrl: row.avatar_url ?? null,
      userType: row.user_type?.toLowerCase() === 'owner' ? 'owner' : 'local',
    });
  }
  return [...unique.values()].sort((a, b) => a.displayName.localeCompare(b.displayName));
}
