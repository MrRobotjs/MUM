import { requestJson } from '../util/apiClient'
import { findServerBySettingsSlug, serverSettingsSlug } from './serverNickname'

/** Radarr hands movies off, Sonarr series. */
export type ArrKind = 'radarr' | 'sonarr'

/** media: what it holds ("movies"); item: the word before "requests" ("movie requests"). */
export const ARR_APPS: Record<ArrKind, { name: string; media: string; item: string }> = {
  radarr: { name: 'Radarr', media: 'movies', item: 'movie' },
  sonarr: { name: 'Sonarr', media: 'series', item: 'series' },
}

export const isArrKind = (value: unknown): value is ArrKind => value === 'radarr' || value === 'sonarr'

export const MINIMUM_AVAILABILITY = [
  { value: 'announced', label: 'Announced' },
  { value: 'inCinemas', label: 'In cinemas' },
  { value: 'released', label: 'Released' },
] as const

export const SERIES_TYPES = [
  { value: 'standard', label: 'Standard' },
  { value: 'daily', label: 'Daily' },
  { value: 'anime', label: 'Anime' },
] as const

/** How each health check result reads on an app's page. */
export const ARR_HEALTH: Record<'online' | 'offline' | 'disabled' | 'unchecked', { label: string; className: string }> = {
  online: { label: 'Connected', className: 'text-status-success' },
  offline: { label: 'Unreachable', className: 'text-destructive' },
  disabled: { label: 'Turned off', className: 'text-muted-foreground' },
  unchecked: { label: 'Not checked yet', className: 'text-muted-foreground' },
}

/** One Radarr or Sonarr server. The API key never reaches the browser. */
export type ArrServer = {
  id: number
  kind: ArrKind
  name: string
  url: string
  key_set: boolean
  is_default: boolean
  enabled: boolean
  quality_profile_id: number
  root_folder: string
  tags: number[]
  minimum_availability: string | null
  series_type: string | null
  season_folders: boolean | null
  search_on_add: boolean
  /** Serves 4K requests; each app has one default of each kind. */
  is_4k: boolean
  /** Adds a tag naming the requester to each title MUM adds. */
  tag_requests: boolean
  /** Where links to the server point, when people reach it at another address; '' when unset. */
  link_url: string
  version: string
  revision: number
}

/** What a server offers for its defaults, read by Test. */
export type ArrInspection = {
  version: string
  quality_profiles: { id: number; name: string }[]
  root_folders: { path: string; free_space: number }[]
  tags: { id: number; label: string }[]
}

/** The add/edit form. An empty api_key keeps the stored key (same address only). */
export type ArrServerValues = {
  name: string
  url: string
  api_key: string
  is_default: boolean
  enabled: boolean
  quality_profile_id: number | null
  root_folder: string
  tags: number[]
  minimum_availability: string
  series_type: string
  season_folders: boolean
  search_on_add: boolean
  is_4k: boolean
  tag_requests: boolean
  link_url: string
}

const positive = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) > 0
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length > 0 && v.length <= max

export function parseArrServer(value: unknown): ArrServer {
  const s = value as ArrServer
  const radarr = s?.kind === 'radarr'
  if (!s || !positive(s.id) || !isArrKind(s.kind) || !text(s.name, 100) || !text(s.url, 512) || s.key_set !== true ||
    typeof s.is_default !== 'boolean' || typeof s.enabled !== 'boolean' || !positive(s.quality_profile_id) || !text(s.root_folder, 1024) ||
    !Array.isArray(s.tags) || s.tags.length > 20 || !s.tags.every(positive) || typeof s.search_on_add !== 'boolean' || typeof s.is_4k !== 'boolean' || typeof s.tag_requests !== 'boolean' ||
    typeof s.link_url !== 'string' || s.link_url.length > 512 || !text(s.version, 64) || !positive(s.revision) ||
    (radarr
      ? !MINIMUM_AVAILABILITY.some((o) => o.value === s.minimum_availability) || s.series_type !== null || s.season_folders !== null
      : s.minimum_availability !== null || !SERIES_TYPES.some((o) => o.value === s.series_type) || typeof s.season_folders !== 'boolean'))
    throw Error('Invalid Radarr/Sonarr server')
  return { id: s.id, kind: s.kind, name: s.name, url: s.url, key_set: true, is_default: s.is_default, enabled: s.enabled, quality_profile_id: s.quality_profile_id,
    root_folder: s.root_folder, tags: [...s.tags], minimum_availability: s.minimum_availability, series_type: s.series_type, season_folders: s.season_folders,
    search_on_add: s.search_on_add, is_4k: s.is_4k, tag_requests: s.tag_requests, link_url: s.link_url, version: s.version, revision: s.revision }
}

export function parseArrServers(value: unknown): ArrServer[] {
  const servers = (value as { servers?: unknown })?.servers
  if (!Array.isArray(servers) || servers.length > 1000) throw Error('Invalid Radarr/Sonarr server list')
  const parsed = servers.map(parseArrServer)
  if (new Set(parsed.map((s) => s.id)).size !== parsed.length) throw Error('Repeated Radarr/Sonarr server')
  return parsed
}

export function parseArrInspection(value: unknown): ArrInspection {
  const v = value as ArrInspection
  if (!v || !text(v.version, 64) || !Array.isArray(v.quality_profiles) || !Array.isArray(v.root_folders) || !Array.isArray(v.tags) ||
    !v.quality_profiles.every((p) => positive(p?.id) && text(p.name, 200)) ||
    !v.root_folders.every((f) => text(f?.path, 1024) && Number.isSafeInteger(f.free_space) && f.free_space >= 0) ||
    !v.tags.every((t) => positive(t?.id) && text(t.label, 200)))
    throw Error('Invalid Radarr/Sonarr test result')
  return {
    version: v.version,
    quality_profiles: v.quality_profiles.map((p) => ({ id: p.id, name: p.name })),
    root_folders: v.root_folders.map((f) => ({ path: f.path, free_space: f.free_space })),
    tags: v.tags.map((t) => ({ id: t.id, label: t.label })),
  }
}

export const emptyArrValues = (first: boolean): ArrServerValues => ({
  name: '', url: '', api_key: '', is_default: first, enabled: true, quality_profile_id: null, root_folder: '', tags: [],
  minimum_availability: 'released', series_type: 'standard', season_folders: true, search_on_add: true, is_4k: false, tag_requests: false, link_url: '',
})

export const arrValuesFromServer = (server: ArrServer): ArrServerValues => ({
  name: server.name, url: server.url, api_key: '', is_default: server.is_default, enabled: server.enabled, quality_profile_id: server.quality_profile_id,
  root_folder: server.root_folder, tags: [...server.tags], minimum_availability: server.minimum_availability ?? 'released',
  series_type: server.series_type ?? 'standard', season_folders: server.season_folders ?? true, search_on_add: server.search_on_add,
  is_4k: server.is_4k, tag_requests: server.tag_requests, link_url: server.link_url,
})

/** Address without trailing slashes, as the server stores it. */
export const normalArrURL = (url: string) => url.trim().replace(/\/+$/, '')

/** A stored key is reused only at the stored address, so a new address needs the key again. */
export const arrKeyNeeded = (values: ArrServerValues, server?: ArrServer) =>
  values.api_key === '' && (!server || normalArrURL(values.url) !== server.url)

/** The body for create or update; kind-specific fields only for their app. */
export function arrServerPayload(kind: ArrKind, values: ArrServerValues, server?: ArrServer) {
  if (values.quality_profile_id === null || !values.root_folder || arrKeyNeeded(values, server)) throw Error('Test the connection and choose the defaults first.')
  return {
    ...(server ? { revision: server.revision } : {}),
    kind,
    name: values.name.trim(),
    url: normalArrURL(values.url),
    api_key: values.api_key,
    is_default: values.is_default,
    enabled: values.enabled,
    quality_profile_id: values.quality_profile_id,
    root_folder: values.root_folder,
    tags: [...values.tags],
    minimum_availability: kind === 'radarr' ? values.minimum_availability : null,
    series_type: kind === 'sonarr' ? values.series_type : null,
    season_folders: kind === 'sonarr' ? values.season_folders : null,
    search_on_add: values.search_on_add,
    is_4k: values.is_4k,
    tag_requests: values.tag_requests,
    link_url: normalArrURL(values.link_url),
  }
}

export async function testArrConnection(kind: ArrKind, values: ArrServerValues, server?: ArrServer): Promise<ArrInspection> {
  if (arrKeyNeeded(values, server)) throw Error('Enter the API key.')
  const { data } = await requestJson<{ data: unknown }>('/api/arr-servers/test', {
    method: 'POST',
    retryAuthentication: false,
    body: JSON.stringify({ kind, url: normalArrURL(values.url), api_key: values.api_key, ...(server ? { server_id: server.id } : {}) }),
  })
  return parseArrInspection(data)
}

/** Reads what a saved server offers, with its stored key. */
export const inspectArrServer = (server: ArrServer) => testArrConnection(server.kind, arrValuesFromServer(server), server)

export async function saveArrServer(kind: ArrKind, values: ArrServerValues, server?: ArrServer): Promise<ArrServer> {
  const { data } = await requestJson<{ data: { server: unknown } }>(server ? `/api/arr-servers/${server.id}` : '/api/arr-servers', {
    method: server ? 'PUT' : 'POST',
    retryAuthentication: false,
    body: JSON.stringify(arrServerPayload(kind, values, server)),
  })
  const saved = parseArrServer(data?.server)
  if (saved.kind !== kind || (server && saved.id !== server.id)) throw Error('Unexpected Radarr/Sonarr save result')
  return saved
}

export async function deleteArrServer(server: ArrServer): Promise<void> {
  await requestJson(`/api/arr-servers/${server.id}`, { method: 'DELETE', retryAuthentication: false, body: JSON.stringify({ revision: server.revision }) })
}

/** The address people open the server at: its link address, or the one MUM uses. */
export const arrOpenURL = (server: ArrServer) => server.link_url || server.url

const asNamedServer = (app: ArrServer) => ({ id: app.id, server_nickname: app.name })

/** An Arr app's part of its page address: its name, or ~id when the name can't be used or another app shares it. */
export const arrAppSlug = (apps: readonly ArrServer[], app: ArrServer) => serverSettingsSlug(apps.map(asNamedServer), asNamedServer(app))

/** The Arr app a page address names, if exactly one does. */
export const findArrApp = (apps: readonly ArrServer[], slug: string): ArrServer | undefined => {
  const found = findServerBySettingsSlug(apps.map(asNamedServer), slug)
  return found ? apps.find((app) => app.id === found.id) : undefined
}
