// The Cache page: a global limit, and for each media server and TMDB artwork
// whether its images share that limit, keep to a limit of their own, or
// aren't kept on disk at all.

export type CacheMode = 'global' | 'override' | 'disabled';
export const CACHE_MODES: Record<CacheMode, string> = { global: 'Use global limit', override: 'Override', disabled: 'Disable' };
export const MAX_CACHE_MB = 1048576;

export type CacheServer = { id: number; name: string; provider: string; mode: CacheMode; limit_mb: number; usage_bytes: number };
export type CacheTMDB = { mode: CacheMode; limit_mb: number; usage_bytes: number };
export type CacheSettings = { limit_mb: number; revision: number; usage_bytes: number; available: boolean; servers: CacheServer[]; tmdb: CacheTMDB };

/** Limits are edited as text so a half-typed number can be shown. */
export type CacheRowForm = { mode: CacheMode; limit: string };
export type CacheForm = { limit: string; servers: Record<number, CacheRowForm>; tmdb: CacheRowForm };

const isMode = (v: unknown): v is CacheMode => v === 'global' || v === 'override' || v === 'disabled';
const isLimit = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 1 && (v as number) <= MAX_CACHE_MB;
const isUsage = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0;

export function parseCacheSettings(v: unknown): CacheSettings {
  const s = v as CacheSettings;
  const row = (r: CacheTMDB) => Boolean(r) && isMode(r.mode) && isLimit(r.limit_mb) && isUsage(r.usage_bytes);
  if (!s || !isLimit(s.limit_mb) || !Number.isSafeInteger(s.revision) || s.revision < 1 || !isUsage(s.usage_bytes) || typeof s.available !== 'boolean'
    || !Array.isArray(s.servers) || s.servers.length > 1000 || !row(s.tmdb)
    || s.servers.some(r => !row(r) || !Number.isSafeInteger(r.id) || r.id < 1 || typeof r.name !== 'string' || typeof r.provider !== 'string')) throw new Error('Cache settings unavailable');
  return {
    limit_mb: s.limit_mb, revision: s.revision, usage_bytes: s.usage_bytes, available: s.available,
    servers: s.servers.map(r => ({ id: r.id, name: r.name, provider: r.provider, mode: r.mode, limit_mb: r.limit_mb, usage_bytes: r.usage_bytes })),
    tmdb: { mode: s.tmdb.mode, limit_mb: s.tmdb.limit_mb, usage_bytes: s.tmdb.usage_bytes },
  };
}

export function cacheForm(s: CacheSettings): CacheForm {
  return {
    limit: String(s.limit_mb),
    servers: Object.fromEntries(s.servers.map(r => [r.id, { mode: r.mode, limit: String(r.limit_mb) }])),
    tmdb: { mode: s.tmdb.mode, limit: String(s.tmdb.limit_mb) },
  };
}

const sameRow = (a: CacheRowForm | undefined, b: CacheRowForm | undefined) => Boolean(a && b) && a!.mode === b!.mode && a!.limit === b!.limit;

/** Whether the form differs from what's saved; changing a value back counts as no change. */
export function cacheFormChanged(form: CacheForm, saved: CacheForm): boolean {
  if (form.limit !== saved.limit || !sameRow(form.tmdb, saved.tmdb)) return true;
  const ids = new Set([...Object.keys(form.servers), ...Object.keys(saved.servers)]);
  return [...ids].some(id => !sameRow(form.servers[Number(id)], saved.servers[Number(id)]));
}

const validLimit = (text: string) => /^\d+$/.test(text) && isLimit(Number(text));

/** The first problem with the form, or null when it can be saved. A row's limit only matters when it overrides. */
export function cacheFormProblem(form: CacheForm, names: Record<number, string>): string | null {
  if (!validLimit(form.limit)) return `Enter a global limit between 1 and ${MAX_CACHE_MB.toLocaleString('en-US')} MB.`;
  const rows: [string, CacheRowForm][] = [...Object.entries(form.servers).map(([id, row]) => [names[Number(id)] ?? 'A server', row] as [string, CacheRowForm]), ['TMDB', form.tmdb]];
  const bad = rows.find(([, row]) => row.mode === 'override' && !validLimit(row.limit));
  return bad ? `Enter a limit for ${bad[0]} between 1 and ${MAX_CACHE_MB.toLocaleString('en-US')} MB.` : null;
}

/** The save request. A row that doesn't override keeps its last saved limit. */
export function cacheSaveBody(form: CacheForm, saved: CacheSettings) {
  const limit = (row: CacheRowForm, fallback: number) => (row.mode === 'override' && validLimit(row.limit) ? Number(row.limit) : fallback);
  return {
    revision: saved.revision,
    limit_mb: Number(form.limit),
    servers: saved.servers.filter(r => form.servers[r.id]).map(r => ({ id: r.id, mode: form.servers[r.id].mode, limit_mb: limit(form.servers[r.id], r.limit_mb) })),
    tmdb: { mode: form.tmdb.mode, limit_mb: limit(form.tmdb, saved.tmdb.limit_mb) },
  };
}

export const cacheSize = (bytes: number) => (bytes >= 1024 ** 3 ? `${(bytes / 1024 ** 3).toFixed(2)} GB` : `${(bytes / 1024 ** 2).toFixed(1)} MB`);
