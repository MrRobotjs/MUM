import { requestJson } from '../util/apiClient';

// People removed from every server they were on. Their MUM accounts are never
// deleted for that: the People page lists them so an administrator keeps or
// deletes each one. Kept people stay listed as kept and can be put back to
// waiting. Deleting uses the usual Delete users edit.

export type AccessReviewPerson = Readonly<{
  uuid: string;
  name: string;
  /** The servers they were on. */
  servers: readonly string[];
  /** When their last server account was removed. */
  removed_at: string;
  /** Kept by an administrator since then. */
  kept: boolean;
}>;

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

function person(value: unknown, seen: Set<string>): AccessReviewPerson {
  const v = value as Record<string, unknown>;
  if (!v || typeof v.uuid !== 'string' || !uuidPattern.test(v.uuid) || seen.has(v.uuid) || typeof v.name !== 'string' ||
      !Array.isArray(v.servers) || !v.servers.every(server => typeof server === 'string') || typeof v.removed_at !== 'string' || typeof v.kept !== 'boolean') throw new Error('Invalid people without server access');
  seen.add(v.uuid);
  return Object.freeze({ uuid: v.uuid, name: v.name, servers: Object.freeze([...v.servers as string[]]), removed_at: v.removed_at, kept: v.kept });
}

export async function readAccessReviews(): Promise<AccessReviewPerson[]> {
  const { data } = await requestJson<{ data?: { people?: unknown } }>('/api/users/without-server-access');
  if (!Array.isArray(data?.people)) throw new Error('Invalid people without server access');
  const seen = new Set<string>();
  return data.people.map(value => person(value, seen));
}

/** Keeps the chosen MUM accounts; returns how many still needed a decision. */
export async function keepAccessReviews(uuids: readonly string[]): Promise<number> {
  if (uuids.length === 0) throw new Error('Choose at least one person to keep');
  const { data } = await requestJson<{ data?: { kept?: unknown } }>('/api/users/without-server-access/keep', {
    method: 'POST', retryAuthentication: false, body: JSON.stringify({ user_uuids: uuids }),
  });
  if (!Number.isSafeInteger(data?.kept)) throw new Error('Invalid keep result');
  return data!.kept as number;
}

/** Puts kept people back to waiting; returns how many were kept. */
export async function restoreAccessReviews(uuids: readonly string[]): Promise<number> {
  if (uuids.length === 0) throw new Error('Choose at least one person to restore');
  const { data } = await requestJson<{ data?: { restored?: unknown } }>('/api/users/without-server-access/restore', {
    method: 'POST', retryAuthentication: false, body: JSON.stringify({ user_uuids: uuids }),
  });
  if (!Number.isSafeInteger(data?.restored)) throw new Error('Invalid restore result');
  return data!.restored as number;
}
