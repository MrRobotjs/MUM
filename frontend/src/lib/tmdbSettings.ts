import { requestJson } from '../util/apiClient'

/** Which TMDB key Discover uses: the owner's own, the one built into MUM, or none. */
export type TMDBKeySource = 'own' | 'built_in' | 'none'

export type TMDBSettings = {
  revision: number
  source: TMDBKeySource
  built_in: boolean
  can_edit: boolean
  updated_at: string | null
}

export const TMDB_SOURCES: Record<TMDBKeySource, string> = {
  own: 'Using your own key',
  built_in: 'Using MUM’s key',
  none: 'Not set up',
}

export function parseTMDBSettings(value: unknown): TMDBSettings {
  const v = value as TMDBSettings
  if (!v || !Number.isSafeInteger(v.revision) || v.revision < 1 || !(v.source in TMDB_SOURCES) || typeof v.built_in !== 'boolean' || typeof v.can_edit !== 'boolean' ||
    (v.updated_at !== null && (typeof v.updated_at !== 'string' || v.updated_at.length > 64)) || (v.source === 'built_in' && !v.built_in))
    throw Error('Invalid TMDB settings')
  return { revision: v.revision, source: v.source, built_in: v.built_in, can_edit: v.can_edit, updated_at: v.updated_at }
}

/** TMDB's API Key (32 hex characters) or API Read Access Token (starts with "eyJ"). */
export function tmdbKeyProblem(input: string): string | null {
  const key = input.trim()
  if (key === '') return 'Paste a key.'
  if (/^[0-9a-f]{32}$/.test(key) || /^eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}$/.test(key)) return key.length > 1024 ? 'That key is too long.' : null
  return 'That doesn’t look like a TMDB API Read Access Token or API Key.'
}

export async function saveTMDBKey(settings: TMDBSettings, key: string): Promise<TMDBSettings> {
  const problem = tmdbKeyProblem(key)
  if (problem) throw Error(problem)
  const { data } = await requestJson<{ data: unknown }>('/api/settings/tmdb', { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision: settings.revision, api_key: key.trim() }) })
  return parseTMDBSettings(data)
}

export async function removeTMDBKey(settings: TMDBSettings): Promise<TMDBSettings> {
  const { data } = await requestJson<{ data: unknown }>('/api/settings/tmdb', { method: 'DELETE', retryAuthentication: false, body: JSON.stringify({ revision: settings.revision }) })
  return parseTMDBSettings(data)
}
