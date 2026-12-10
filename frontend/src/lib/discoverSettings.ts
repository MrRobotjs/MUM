import { requestJson } from '../util/apiClient'

/** Settings → Discover: browsing, and which media types can be requested. */
export const DISCOVER_SETTINGS_PATH = '/api/settings/discover'

export type DiscoverSettings = {
  enabled: boolean
  movies: boolean
  tv: boolean
  revision: number
  radarrReady: boolean
  sonarrReady: boolean
  tmdb: boolean
}

export type DiscoverSettingsForm = Pick<DiscoverSettings, 'enabled' | 'movies' | 'tv'>

export function parseDiscoverSettings(value: unknown): DiscoverSettings {
  const d = value as Record<string, unknown> | null
  if (!d || typeof d.enabled !== 'boolean' || typeof d.movies !== 'boolean' || typeof d.tv !== 'boolean' || typeof d.tmdb !== 'boolean'
    || typeof d.radarr_ready !== 'boolean' || typeof d.sonarr_ready !== 'boolean'
    || typeof d.revision !== 'number' || !Number.isSafeInteger(d.revision) || d.revision < 1) {
    throw Error('Invalid Discover settings')
  }
  return { enabled: d.enabled, movies: d.movies, tv: d.tv, revision: d.revision, radarrReady: d.radarr_ready, sonarrReady: d.sonarr_ready, tmdb: d.tmdb }
}

export async function fetchDiscoverSettings(path: string): Promise<DiscoverSettings> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDiscoverSettings(data)
}

export const discoverSettingsForm = (s: DiscoverSettings): DiscoverSettingsForm => ({ enabled: s.enabled, movies: s.movies, tv: s.tv })

export const discoverSettingsChanged = (form: DiscoverSettingsForm, s: DiscoverSettings) => form.enabled !== s.enabled || form.movies !== s.movies || form.tv !== s.tv

/**
 * Why the form can't be saved, or null. Turning on a media type's requests
 * needs its Radarr or Sonarr; one already on may stay on without it.
 */
export function discoverSettingsProblem(form: DiscoverSettingsForm, saved: DiscoverSettings): string | null {
  if (form.movies && !saved.movies && !saved.radarrReady) return 'Add a Radarr server first'
  if (form.tv && !saved.tv && !saved.sonarrReady) return 'Add a Sonarr server first'
  return null
}

export async function saveDiscoverSettings(form: DiscoverSettingsForm, revision: number): Promise<void> {
  await requestJson(DISCOVER_SETTINGS_PATH, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision, enabled: form.enabled, movies: form.movies, tv: form.tv }),
  })
}

/** What can be browsed and requested now; requests is movies or shows. movies4K and tv4K need a default 4K server. */
export type DiscoverFeature = { discover: boolean; movies: boolean; tv: boolean; requests: boolean; movies4K: boolean; tv4K: boolean }

export function discoverFeatureFrom(flags: Record<string, boolean> | undefined): DiscoverFeature {
  const movies = flags?.request_movies === true
  const tv = flags?.request_tv === true
  return { discover: flags?.discover === true, movies, tv, requests: movies || tv,
    movies4K: movies && flags?.request_movies_4k === true, tv4K: tv && flags?.request_tv_4k === true }
}
