import { requestJson } from '../util/apiClient';

// Server accounts that are probably the MUM owner's own: each server's owner
// account, the account MUM's key belongs to, or (where a service tells
// neither) its administrators. Only the owner sees them, and nothing links
// until they accept, since a linked account signs in as the owner.

export type AccountStanding = 'owner' | 'key' | 'admin';

export type YourAccount = Readonly<{
  service: string;
  serverId: number;
  server: string;
  serviceType: string;
  username: string;
  email: string;
  standing: AccountStanding;
  /** The MUM account it is on now, if any. */
  holder: string | null;
  holderName: string;
  /** Proven yours: a Plex owner account whose Plex ID you signed in with. */
  verified: boolean;
  dismissed: boolean;
}>;

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const isUuid = (value: unknown): value is string => typeof value === 'string' && uuidPattern.test(value);
const standings: readonly string[] = ['owner', 'key', 'admin'];

function account(value: unknown, seen: Set<string>): YourAccount {
  const v = value as Record<string, unknown>;
  if (!v || !isUuid(v.service_uuid) || seen.has(v.service_uuid) || !Number.isSafeInteger(v.server_id) || !standings.includes(v.standing as string) ||
      !(v.holder_uuid === null || isUuid(v.holder_uuid)) || typeof v.verified !== 'boolean' || typeof v.dismissed !== 'boolean' ||
      ![v.server_nickname, v.service_type, v.username, v.email, v.holder_name].every(field => typeof field === 'string')) throw new Error('Invalid accounts');
  seen.add(v.service_uuid);
  return Object.freeze({
    service: v.service_uuid, serverId: v.server_id as number, server: v.server_nickname as string, serviceType: v.service_type as string,
    username: v.username as string, email: v.email as string, standing: v.standing as AccountStanding,
    holder: v.holder_uuid as string | null, holderName: v.holder_name as string, verified: v.verified, dismissed: v.dismissed,
  });
}

export async function readYourAccounts(): Promise<YourAccount[]> {
  const { data } = await requestJson<{ data?: { accounts?: unknown } }>('/api/users/your-accounts');
  if (!Array.isArray(data?.accounts)) throw new Error('Invalid accounts');
  const seen = new Set<string>();
  return data.accounts.map(value => account(value, seen));
}

/** Links the account to you, or dismisses or restores it. */
export async function answerYourAccount(a: YourAccount, action: 'link' | 'dismiss' | 'restore'): Promise<void> {
  await requestJson('/api/users/your-accounts/' + action, {
    method: 'POST', retryAuthentication: false, body: JSON.stringify({ service_uuid: a.service }),
  });
}
