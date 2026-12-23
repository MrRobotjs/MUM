// The Cache page: a global limit, and for each media server and picture
// catalogue whether its images share that limit, keep to a limit of their own, or
// aren't kept on disk at all.

export type CacheMode = 'global' | 'override' | 'disabled';
export const CACHE_MODES: Record<CacheMode, string> = { global: 'Use global limit', override: 'Override', disabled: 'Disable' };
export const MAX_CACHE_MB = 1048576;

export type CacheServer = { id: number; name: string; provider: string; mode: CacheMode; limit_mb: number; usage_bytes: number };
/** A public source of pictures that belong to no media server, such as TMDB. */
export type CacheCatalogue = { id: string; name: string; mode: CacheMode; limit_mb: number; usage_bytes: number };
export type CacheSettings = { limit_mb: number; revision: number; usage_bytes: number; available: boolean; servers: CacheServer[]; catalogues: CacheCatalogue[] };

/** Limits are edited as text so a half-typed number can be shown. */
export type CacheRowForm = { mode: CacheMode; limit: string };
export type CacheForm = { limit: string; servers: Record<number, CacheRowForm>; catalogues: Record<string, CacheRowForm> };

const isMode = (v: unknown): v is CacheMode => v === 'global' || v === 'override' || v === 'disabled';
const isLimit = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 1 && (v as number) <= MAX_CACHE_MB;
const isUsage = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0;

export function parseCacheSettings(v: unknown): CacheSettings {
  const s = v as CacheSettings;
  const row = (r: CacheServer | CacheCatalogue) => Boolean(r) && typeof r.name === 'string' && isMode(r.mode) && isLimit(r.limit_mb) && isUsage(r.usage_bytes);
  if (!s || !isLimit(s.limit_mb) || !Number.isSafeInteger(s.revision) || s.revision < 1 || !isUsage(s.usage_bytes) || typeof s.available !== 'boolean'
    || !Array.isArray(s.servers) || s.servers.length > 1000 || !Array.isArray(s.catalogues) || s.catalogues.length > 100
    || s.catalogues.some(r => !row(r) || typeof r.id !== 'string' || !r.id)
    || s.servers.some(r => !row(r) || !Number.isSafeInteger(r.id) || r.id < 1 || typeof r.provider !== 'string')) throw new Error('Cache settings unavailable');
  return {
    limit_mb: s.limit_mb, revision: s.revision, usage_bytes: s.usage_bytes, available: s.available,
    servers: s.servers.map(r => ({ id: r.id, name: r.name, provider: r.provider, mode: r.mode, limit_mb: r.limit_mb, usage_bytes: r.usage_bytes })),
    catalogues: s.catalogues.map(r => ({ id: r.id, name: r.name, mode: r.mode, limit_mb: r.limit_mb, usage_bytes: r.usage_bytes })),
  };
}

export function cacheForm(s: CacheSettings): CacheForm {
  return {
    limit: String(s.limit_mb),
    servers: Object.fromEntries(s.servers.map(r => [r.id, { mode: r.mode, limit: String(r.limit_mb) }])),
    catalogues: Object.fromEntries(s.catalogues.map(r => [r.id, { mode: r.mode, limit: String(r.limit_mb) }])),
  };
}

const sameRow = (a: CacheRowForm | undefined, b: CacheRowForm | undefined) => Boolean(a && b) && a!.mode === b!.mode && a!.limit === b!.limit;

/** Whether the form differs from what's saved; changing a value back counts as no change. */
export function cacheFormChanged(form: CacheForm, saved: CacheForm): boolean {
  const differ = (a: Record<string, CacheRowForm>, b: Record<string, CacheRowForm>) => [...new Set([...Object.keys(a), ...Object.keys(b)])].some(id => !sameRow(a[id], b[id]));
  return form.limit !== saved.limit || differ(form.servers, saved.servers) || differ(form.catalogues, saved.catalogues);
}

const validLimit = (text: string) => /^\d+$/.test(text) && isLimit(Number(text));

/** The first problem with the form, or null when it can be saved. A row's limit only matters when it overrides. */
export function cacheFormProblem(form: CacheForm, saved: CacheSettings): string | null {
  if (!validLimit(form.limit)) return `Enter a global limit between 1 and ${MAX_CACHE_MB.toLocaleString('en-US')} MB.`;
  const wrong = (row: CacheRowForm | undefined) => row?.mode === 'override' && !validLimit(row.limit);
  const bad = saved.servers.find(r => wrong(form.servers[r.id])) ?? saved.catalogues.find(r => wrong(form.catalogues[r.id]));
  return bad ? `Enter a limit for ${bad.name} between 1 and ${MAX_CACHE_MB.toLocaleString('en-US')} MB.` : null;
}

/** The save request. A row that doesn't override keeps its last saved limit. */
export function cacheSaveBody(form: CacheForm, saved: CacheSettings) {
  const limit = (row: CacheRowForm, fallback: number) => (row.mode === 'override' && validLimit(row.limit) ? Number(row.limit) : fallback);
  return {
    revision: saved.revision,
    limit_mb: Number(form.limit),
    servers: saved.servers.filter(r => form.servers[r.id]).map(r => ({ id: r.id, mode: form.servers[r.id].mode, limit_mb: limit(form.servers[r.id], r.limit_mb) })),
    catalogues: saved.catalogues.filter(r => form.catalogues[r.id]).map(r => ({ id: r.id, mode: form.catalogues[r.id].mode, limit_mb: limit(form.catalogues[r.id], r.limit_mb) })),
  };
}

export const cacheSize = (bytes: number) => (bytes >= 1024 ** 3 ? `${(bytes / 1024 ** 3).toFixed(2)} GB` : `${(bytes / 1024 ** 2).toFixed(1)} MB`);
