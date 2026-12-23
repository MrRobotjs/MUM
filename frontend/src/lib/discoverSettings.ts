import { requestJson } from '../util/apiClient'

/**
 * Settings → Discover: browsing, and whether new requests can be made
 * (requestsEnabled). Which media types can be requested follows
 * the Arr apps that take requests (radarrReady, sonarrReady, lidarrReady).
 */
export const DISCOVER_SETTINGS_PATH = '/api/settings/discover'

export type DiscoverSettings = {
  enabled: boolean
  requestsEnabled: boolean
  revision: number
  radarrReady: boolean
  sonarrReady: boolean
  lidarrReady: boolean
  tmdb: boolean
}

export type DiscoverSettingsForm = Pick<DiscoverSettings, 'enabled' | 'requestsEnabled'>

export function parseDiscoverSettings(value: unknown): DiscoverSettings {
  const d = value as Record<string, unknown> | null
  if (!d || typeof d.enabled !== 'boolean' || typeof d.requests_enabled !== 'boolean' || typeof d.tmdb !== 'boolean'
    || typeof d.radarr_ready !== 'boolean' || typeof d.sonarr_ready !== 'boolean' || typeof d.lidarr_ready !== 'boolean'
    || typeof d.revision !== 'number' || !Number.isSafeInteger(d.revision) || d.revision < 1) {
    throw Error('Invalid Discover settings')
  }
  return { enabled: d.enabled, requestsEnabled: d.requests_enabled, revision: d.revision, radarrReady: d.radarr_ready, sonarrReady: d.sonarr_ready, lidarrReady: d.lidarr_ready, tmdb: d.tmdb }
}

export async function fetchDiscoverSettings(path: string): Promise<DiscoverSettings> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDiscoverSettings(data)
}

export const discoverSettingsForm = (s: DiscoverSettings): DiscoverSettingsForm => ({ enabled: s.enabled, requestsEnabled: s.requestsEnabled })

export const discoverSettingsChanged = (form: DiscoverSettingsForm, s: DiscoverSettings) =>
  form.enabled !== s.enabled || form.requestsEnabled !== s.requestsEnabled

export async function saveDiscoverSettings(form: DiscoverSettingsForm, revision: number): Promise<void> {
  await requestJson(DISCOVER_SETTINGS_PATH, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision, enabled: form.enabled, requests_enabled: form.requestsEnabled }),
  })
}

/** What can be browsed and requested now; requests is any of them. movies4K and tv4K need a 4K app that takes requests. */
export type DiscoverFeature = { discover: boolean; movies: boolean; tv: boolean; music: boolean; requests: boolean; movies4K: boolean; tv4K: boolean }

export function discoverFeatureFrom(flags: Record<string, boolean> | undefined): DiscoverFeature {
  const movies = flags?.request_movies === true
  const tv = flags?.request_tv === true
  const music = flags?.request_music === true
  return { discover: flags?.discover === true, movies, tv, music, requests: movies || tv || music,
    movies4K: movies && flags?.request_movies_4k === true, tv4K: tv && flags?.request_tv_4k === true }
}
