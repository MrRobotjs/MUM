import { requestJson } from '../util/apiClient';

// Badges are what a server reports about one of its accounts (downloads, Plex
// Home, sharing back, owning the Plex server). Each service has its own look
// for each badge; only server sync decides who has one.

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

/** How one service's badge looks. A null colour follows the server's colour. */
export type BadgeLook = {
  badge: BadgeKind;
  name: string;
  description: string | null;
  color: string | null;
  icon: string | null;
  badge_style: BadgeStyle;
};

export type BadgeCatalog = {
  revision: string;
  canEdit: boolean;
  services: { serviceType: string; badges: BadgeLook[] }[];
};

export type BadgeLookValues = Omit<BadgeLook, 'badge'>;

const fail = (): never => { throw new Error('Unexpected badges'); };
const record = (v: unknown): Record<string, unknown> => (v && typeof v === 'object' && !Array.isArray(v) ? v as Record<string, unknown> : fail());
const text = (v: unknown): string => (typeof v === 'string' ? v : fail());
const optionalText = (v: unknown): string | null => (v === null || v === undefined ? null : text(v));
const kind = (v: unknown): BadgeKind => (BADGE_KINDS.includes(v as BadgeKind) ? v as BadgeKind : fail());
const style = (v: unknown): BadgeStyle => (v === 'default' || v === 'fill' || v === 'outline' ? v : fail());
const color = (v: unknown): string | null => (v === null || v === undefined ? null : typeof v === 'string' && /^#[0-9a-f]{6}$/i.test(v) ? v : fail());
const service = (v: unknown): string => (typeof v === 'string' && /^[a-z]{1,32}$/.test(v) ? v : fail());

function look(raw: unknown): BadgeLook {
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

export function parseBadgeCatalog(value: unknown): BadgeCatalog {
  const v = record(value);
  if (typeof v.revision !== 'string' || !/^[1-9][0-9]{0,18}$/.test(v.revision) || typeof v.can_edit !== 'boolean' || !Array.isArray(v.services)) fail();
  return {
    revision: v.revision as string,
    canEdit: v.can_edit as boolean,
    services: (v.services as unknown[]).map((raw) => {
      const s = record(raw);
      if (!Array.isArray(s.badges)) fail();
      return { serviceType: service(s.service_type), badges: (s.badges as unknown[]).map(look) };
    }),
  };
}

export async function readBadgeCatalog(): Promise<BadgeCatalog> {
  const { data } = await requestJson<{ data?: unknown }>('/api/badges', { retryAuthentication: false });
  return parseBadgeCatalog(data);
}

/** Saves one service's badge look against the catalogue it was edited from. */
export async function changeBadgeLook(base: BadgeCatalog, serviceType: string, badge: BadgeKind, values: BadgeLookValues): Promise<BadgeCatalog> {
  if (!base.canEdit) throw new Error('Only the owner can change badges.');
  const { data } = await requestJson<{ data?: unknown }>(`/api/badges/${encodeURIComponent(serviceType)}/${encodeURIComponent(badge)}`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ expected_revision: base.revision, ...values }),
  });
  return parseBadgeCatalog(data);
}

/** The Users page filter value for one service's badge. */
export const badgeFilterValue = (serviceType: string, badge: BadgeKind) => `${serviceType}.${badge}`;

export function parseBadgeFilter(value: string): { serviceType: string; badge: BadgeKind } | null {
  const [serviceType, badge] = value.split('.');
  return serviceType && /^[a-z]{1,32}$/.test(serviceType) && BADGE_KINDS.includes(badge as BadgeKind) ? { serviceType, badge: badge as BadgeKind } : null;
}
