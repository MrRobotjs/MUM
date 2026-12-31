import { requestJson } from '../util/apiClient';

// Badges are what a server reports about one of its accounts (downloads, Plex
// Home, sharing back, owning the Plex server). Their looks are fixed and take
// the colour of the server the account is on; only server sync decides who
// has one.

export type BadgeKind = 'server_owner' | 'home_user' | 'shares_back' | 'downloads';
export const BADGE_KINDS: readonly BadgeKind[] = ['server_owner', 'home_user', 'shares_back', 'downloads'];
export type BadgeStyle = 'default' | 'fill' | 'outline';

/** A badge on a listed account. A null colour shows the service's colour. */
export type AccountBadge = {
  service_type: string;
  badge: BadgeKind;
  name: string;
  description: string | null;
  color: string | null;
  icon: string | null;
  badge_style: BadgeStyle;
  server_nickname: string;
};

/** One badge a server can report, and how many of its accounts have it. */
export type ReportedBadge = {
  badge: BadgeKind;
  name: string;
  description: string;
  icon: string;
  badge_style: BadgeStyle;
  count: number;
};

/** A server and the badges it can report. A null colour shows the service's colour. */
export type ServerBadges = {
  serverId: number;
  serverNickname: string;
  serviceType: string;
  color: string | null;
  badges: ReportedBadge[];
};

export type BadgeCatalog = { servers: ServerBadges[] };

const fail = (): never => { throw new Error('Unexpected badges'); };
const record = (v: unknown): Record<string, unknown> => (v && typeof v === 'object' && !Array.isArray(v) ? v as Record<string, unknown> : fail());
const text = (v: unknown): string => (typeof v === 'string' ? v : fail());
const optionalText = (v: unknown): string | null => (v === null || v === undefined ? null : text(v));
const kind = (v: unknown): BadgeKind => (BADGE_KINDS.includes(v as BadgeKind) ? v as BadgeKind : fail());
const style = (v: unknown): BadgeStyle => (v === 'default' || v === 'fill' || v === 'outline' ? v : fail());
const color = (v: unknown): string | null => (v === null || v === undefined ? null : typeof v === 'string' && /^#[0-9a-f]{6}$/i.test(v) ? v : fail());
const service = (v: unknown): string => (typeof v === 'string' && /^[a-z]{1,32}$/.test(v) ? v : fail());

function look(raw: unknown) {
  const b = record(raw);
  return { badge: kind(b.badge), name: text(b.name), description: optionalText(b.description), color: color(b.color), icon: optionalText(b.icon), badge_style: style(b.badge_style) };
}

/** Badges on a listed account, checked before use. */
export function parseAccountBadges(value: unknown): AccountBadge[] {
  if (value === undefined || value === null) return [];
  if (!Array.isArray(value)) fail();
  return (value as unknown[]).map((raw) => {
    const b = record(raw);
    return { ...look(b), service_type: service(b.service_type), server_nickname: optionalText(b.server_nickname) ?? '' };
  });
}

const count = (v: unknown): number => (Number.isSafeInteger(v) && (v as number) >= 0 ? v as number : fail());

export function parseBadgeCatalog(value: unknown): BadgeCatalog {
  const v = record(value);
  if (!Array.isArray(v.servers)) fail();
  return {
    servers: (v.servers as unknown[]).map((raw) => {
      const s = record(raw);
      if (!Number.isSafeInteger(s.server_id) || !Array.isArray(s.badges)) fail();
      return {
        serverId: s.server_id as number,
        serverNickname: text(s.server_nickname),
        serviceType: service(s.service_type),
        color: color(s.color),
        badges: (s.badges as unknown[]).map((rawBadge) => {
          const b = record(rawBadge);
          return { badge: kind(b.badge), name: text(b.name), description: text(b.description), icon: text(b.icon), badge_style: style(b.badge_style), count: count(b.count) };
        }),
      };
    }),
  };
}

export async function readBadgeCatalog(): Promise<BadgeCatalog> {
  const { data } = await requestJson<{ data?: unknown }>('/api/badges', { retryAuthentication: false });
  return parseBadgeCatalog(data);
}

/** The Users badge filter's choices: each service type once, with the badges its servers report. */
export function badgeFilterGroups(catalog: BadgeCatalog | undefined): { serviceType: string; badges: ReportedBadge[] }[] {
  const groups: { serviceType: string; badges: ReportedBadge[] }[] = [];
  for (const server of catalog?.servers ?? []) {
    if (!groups.some((group) => group.serviceType === server.serviceType)) groups.push({ serviceType: server.serviceType, badges: server.badges });
  }
  return groups;
}

/** The People page filter value for one service's badge. */
export const badgeFilterValue = (serviceType: string, badge: BadgeKind) => `${serviceType}.${badge}`;

export function parseBadgeFilter(value: string): { serviceType: string; badge: BadgeKind } | null {
  const [serviceType, badge] = value.split('.');
  return serviceType && /^[a-z]{1,32}$/.test(serviceType) && BADGE_KINDS.includes(badge as BadgeKind) ? { serviceType, badge: badge as BadgeKind } : null;
}
