import { requestJson } from '../util/apiClient';

// Sync gives every server account its own MUM account, so one person on two
// services starts as two people. A server account on a MUM account nobody has
// used, whose email belongs to someone else, is suggested for that person.
// Nothing is linked until an administrator accepts. A dismissed suggestion
// stays listed so it can be restored or linked later.

export type LinkSuggestion = Readonly<{
  /** The server account to move. */
  service: string;
  serverId: number;
  server: string;
  serviceType: string;
  username: string;
  email: string;
  /** The unused MUM account it is on now. */
  from: string;
  /** The person it would join. */
  person: string;
  personName: string;
  dismissed: boolean;
}>;

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const isUuid = (value: unknown): value is string => typeof value === 'string' && uuidPattern.test(value);

function suggestion(value: unknown, seen: Set<string>): LinkSuggestion {
  const v = value as Record<string, unknown>;
  if (!v || !isUuid(v.service_uuid) || !isUuid(v.from_uuid) || !isUuid(v.user_uuid) || !Number.isSafeInteger(v.server_id) ||
      ![v.server_nickname, v.service_type, v.username, v.email, v.user_name].every(field => typeof field === 'string') || typeof v.dismissed !== 'boolean') throw new Error('Invalid link suggestions');
  const key = `${v.service_uuid}>${v.user_uuid}`;
  if (seen.has(key)) throw new Error('Invalid link suggestions');
  seen.add(key);
  return Object.freeze({
    service: v.service_uuid, serverId: v.server_id as number, server: v.server_nickname as string, serviceType: v.service_type as string,
    username: v.username as string, email: v.email as string, from: v.from_uuid, person: v.user_uuid, personName: v.user_name as string, dismissed: v.dismissed as boolean,
  });
}

export async function readLinkSuggestions(): Promise<LinkSuggestion[]> {
  const { data } = await requestJson<{ data?: { suggestions?: unknown } }>('/api/users/link-suggestions');
  if (!Array.isArray(data?.suggestions)) throw new Error('Invalid link suggestions');
  const seen = new Set<string>();
  return data.suggestions.map(value => suggestion(value, seen));
}

const answer = (path: string, s: LinkSuggestion) => requestJson('/api/users/link-suggestions/' + path, {
  method: 'POST', retryAuthentication: false, body: JSON.stringify({ service_uuid: s.service, user_uuid: s.person }),
});

/** Moves the server account to the suggested person. */
export async function linkSuggested(s: LinkSuggestion): Promise<void> { await answer('accept', s); }

/** Turns the suggestion down; it stays listed as dismissed. */
export async function dismissSuggestion(s: LinkSuggestion): Promise<void> { await answer('dismiss', s); }

/** Puts a dismissed suggestion back. */
export async function restoreSuggestion(s: LinkSuggestion): Promise<void> { await answer('restore', s); }
