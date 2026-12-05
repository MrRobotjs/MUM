// Roles on a listed account, highest first. A role is "administrator" when it
// carries the Administrator permission; a role without permissions is a label.

export type AccountRole = {
  id: string;
  name: string;
  color: string | null;
  icon: string | null;
  badge_style: string;
  description: string | null;
  administrator: boolean;
};

const fail = (): never => { throw new Error('Unexpected roles'); };
const optionalText = (v: unknown): string | null => (v === null || v === undefined ? null : typeof v === 'string' ? v : fail());

export function parseAccountRoles(value: unknown): AccountRole[] {
  if (value === undefined || value === null) return [];
  if (!Array.isArray(value) || value.length > 1000) fail();
  return (value as unknown[]).map((raw) => {
    const r = raw && typeof raw === 'object' ? raw as Record<string, unknown> : fail();
    if (typeof r.id !== 'string' || !/^[A-Za-z0-9_-]{1,128}$/.test(r.id) || typeof r.name !== 'string' || !r.name || typeof r.administrator !== 'boolean'
      || !['default', 'fill', 'outline'].includes(r.badge_style as string)) fail();
    return { id: r.id as string, name: r.name as string, color: optionalText(r.color), icon: optionalText(r.icon), badge_style: r.badge_style as string, description: optionalText(r.description), administrator: r.administrator as boolean };
  });
}
