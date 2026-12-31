import { requestJson } from '../util/apiClient';

// User sync requests return once the sync has finished, with its results.

export type UserSyncCounts = { added: number; updated: number; removed: number };
export async function syncServerUsers(serverId: number): Promise<UserSyncCounts> {
  const response = await requestJson<{ data: UserSyncCounts }>(`/api/servers/${serverId}/sync-users`, { method: 'POST' });
  return response.data;
}

// "no changes needed" when the sync found nothing to change.
export function userSyncChanges({ added, updated, removed }: UserSyncCounts): string {
  if (added === 0 && updated === 0 && removed === 0) return 'no changes needed';
  return `${added} added, ${updated} updated, ${removed} removed`;
}
