import { accessState, type AccessState } from './profileMetadata';
import { parseAccountBadges, type AccountBadge } from './serviceBadges';

/** One server account a person owns, as their card shows it. */
export type PersonServer = {
  uuid: string;
  server_id: number;
  server_nickname: string;
  service_type: string;
  username: string;
  email: string | null;
  service_join_date: string | null;
  access_expires_at: string | null;
  access_state?: AccessState | null;
  last_streamed_at: string | null;
  /** What was watched last with it, for who can see history. */
  last_played: { title: string; parent_title: string | null } | null;
  libraries: string[];
  has_all_libraries: boolean;
  badges: AccountBadge[];
  /** Their picture on that server, when it has one. */
  avatar_url: string | null;
};

const fail = (): never => { throw new Error('Unexpected servers'); };
const record = (v: unknown): Record<string, unknown> => (v && typeof v === 'object' && !Array.isArray(v) ? v as Record<string, unknown> : fail());
const text = (v: unknown): string => (typeof v === 'string' ? v : fail());
const optional = (v: unknown): string | null => (v === null || v === undefined ? null : text(v));

const lastPlayed = (v: unknown): PersonServer['last_played'] => {
  if (v === null || v === undefined) return null;
  const play = record(v);
  return { title: text(play.title), parent_title: optional(play.parent_title) };
};

/** Checks the servers list a person's row carries; a row without one has none. */
export function parsePersonServers(value: unknown): PersonServer[] {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > 20) fail();
  return (value as unknown[]).map((entry) => {
    const v = record(entry);
    const uuid = text(v.uuid), serviceType = text(v.service_type);
    if (!/^[A-Za-z0-9-]{1,64}$/.test(uuid) || !/^[a-z0-9_]{1,32}$/.test(serviceType) || !Number.isSafeInteger(v.server_id)
      || !Array.isArray(v.libraries) || typeof v.has_all_libraries !== 'boolean') fail();
    let badges: AccountBadge[];
    try { badges = parseAccountBadges(v.badges); } catch { return fail(); }
    return {
      uuid, server_id: v.server_id as number, server_nickname: text(v.server_nickname), service_type: serviceType, username: text(v.username),
      email: optional(v.email), service_join_date: optional(v.service_join_date), access_expires_at: optional(v.access_expires_at),
      last_streamed_at: optional(v.last_streamed_at), last_played: lastPlayed(v.last_played), libraries: (v.libraries as unknown[]).map(text), has_all_libraries: v.has_all_libraries as boolean, badges,
      avatar_url: optional(v.avatar_url), access_state: accessState(v.access_state),
    };
  });
}

const time = (value: string) => { const t = Date.parse(value); return Number.isNaN(t) ? Infinity : t; };

/** What a person's card shows for all their servers together. */
export function personSummary(servers: readonly PersonServer[]) {
  let earliestJoin: string | null = null;
  let soonestExpiry: { at: string; server: string } | null = null;
  for (const server of servers) {
    if (server.service_join_date && (earliestJoin === null || time(server.service_join_date) < time(earliestJoin))) earliestJoin = server.service_join_date;
    if (server.access_expires_at && (soonestExpiry === null || time(server.access_expires_at) < time(soonestExpiry.at))) soonestExpiry = { at: server.access_expires_at, server: server.server_nickname };
  }
  return { earliestJoin, soonestExpiry };
}

type SelectableUser = {
  uuid: string;
  user_type: string;
  display_name?: string;
  username?: string;
  server_nickname?: string;
  servers?: readonly PersonServer[];
};

/**
 * What bulk actions act on: a ticked person is their MUM account and each of
 * their server accounts; a server account on its own is itself.
 */
export function expandPersonSelection(users: readonly SelectableUser[], selected: ReadonlySet<string>) {
  const ids = new Set<string>();
  const names: Record<string, string> = {};
  for (const user of users) {
    if (!selected.has(user.uuid)) continue;
    const name = user.display_name || user.username || user.uuid;
    ids.add(user.uuid);
    if (user.user_type === 'service') {
      names[user.uuid] = user.server_nickname ? `${name} · ${user.server_nickname}` : name;
      continue;
    }
    names[user.uuid] = `${name} (MUM account)`;
    for (const server of user.servers ?? []) {
      ids.add(server.uuid);
      names[server.uuid] = `${name} · ${server.server_nickname}`;
    }
  }
  // Accounts ticked on another page are not in this list; they stay selected as they are.
  for (const uuid of selected) ids.add(uuid);
  return { ids, names };
}
