import { requestJson } from '../util/apiClient'
import type { RequestMediaType } from './requests'
import { findServerBySettingsSlug, serverSettingsSlug } from './serverNickname'

/** Every type of Arr app, in the order they're offered. */
export const ARR_KINDS = ['radarr', 'sonarr', 'lidarr'] as const
export type RequestDeletionMode = 'mum' | 'both' | 'ask'
export const isRequestDeletionMode = (value: unknown): value is RequestDeletionMode => value === 'mum' || value === 'both' || value === 'ask'

export type ArrKind = (typeof ARR_KINDS)[number]

/**
 * media: what it holds ("movies"); item: the word before "requests" ("movie requests");
 * searches: what Keep searching looks for; port: where it usually listens;
 * requests: what people can request from it, and requestType the type of those requests;
 * art: the shape of its artwork.
 */
export const ARR_APPS: Record<ArrKind, { name: string; media: string; item: string; searches: string; port: number; requests: string; requestType: RequestMediaType; art: string }> = {
  radarr: { name: 'Radarr', media: 'movies', item: 'movie', searches: 'movies', port: 7878, requests: 'Movies', requestType: 'movie', art: 'aspect-2/3' },
  sonarr: { name: 'Sonarr', media: 'TV shows', item: 'series', searches: 'episodes', port: 8989, requests: 'TV shows', requestType: 'tv', art: 'aspect-2/3' },
  lidarr: { name: 'Lidarr', media: 'music', item: 'album', searches: 'albums', port: 8686, requests: 'Albums', requestType: 'album', art: 'aspect-square' },
}

export const isArrKind = (value: unknown): value is ArrKind => ARR_KINDS.includes(value as ArrKind)

/** The type of app that takes this type of request. */
export const arrKindFor = (type: RequestMediaType) => ARR_KINDS.find((kind) => ARR_APPS[kind].requestType === type)!

/** Whether what adding a title needs was chosen. A Lidarr app can be without it; it can't take requests until then. */
export const hasRequestSettings = (app: Pick<ArrApp, 'quality_profile_id'>) => app.quality_profile_id !== 0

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

/** One Arr app. The API key never reaches the browser. */
export type ArrApp = {
  id: number
  kind: ArrKind
  name: string
  url: string
  key_set: boolean
  is_default: boolean
  enabled: boolean
  /** 0, like metadata_profile_id and root_folder '', on a Lidarr app without request settings. */
  quality_profile_id: number
  /** Which kinds of albums Lidarr gets for an artist MUM adds; 0 on other apps. */
  metadata_profile_id: number
  root_folder: string
  tags: number[]
  minimum_availability: string | null
  series_type: string | null
  season_folders: boolean | null
  search_on_add: boolean
  /** Takes 4K requests instead of standard ones. */
  is_4k: boolean
  /** Adds a tag naming the requester to each title MUM adds. */
  tag_requests: boolean
  request_deletion: RequestDeletionMode
  /** Where links to the app point, when people reach it at another address; '' when unset. */
  link_url: string
  version: string
  revision: number
}

/** What an app offers for its defaults, read by Test. */
export type ArrInspection = {
  version: string
  quality_profiles: { id: number; name: string }[]
  /** Only Lidarr has them. */
  metadata_profiles: { id: number; name: string }[]
  root_folders: { path: string; free_space: number }[]
  tags: { id: number; label: string }[]
}

/** The add/edit form. An empty api_key keeps the stored key (same address only). */
export type ArrAppValues = {
  name: string
  url: string
  api_key: string
  is_default: boolean
  enabled: boolean
  quality_profile_id: number | null
  metadata_profile_id: number | null
  root_folder: string
  tags: number[]
  minimum_availability: string
  series_type: string
  season_folders: boolean
  search_on_add: boolean
  is_4k: boolean
  tag_requests: boolean
  request_deletion: RequestDeletionMode
  link_url: string
}

const positive = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) > 0
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length > 0 && v.length <= max

export function parseArrApp(value: unknown): ArrApp {
  const s = value as ArrApp
  if (!s || !positive(s.id) || !isArrKind(s.kind) || !text(s.name, 100) || !text(s.url, 512) || s.key_set !== true ||
    typeof s.is_default !== 'boolean' || typeof s.enabled !== 'boolean' ||
    (s.kind === 'lidarr' && s.quality_profile_id === 0
      ? s.is_default || s.metadata_profile_id !== 0 || s.root_folder !== ''
      : !positive(s.quality_profile_id) || !text(s.root_folder, 1024) || (s.kind === 'lidarr' ? !positive(s.metadata_profile_id) : s.metadata_profile_id !== 0)) ||
    !Array.isArray(s.tags) || s.tags.length > 20 || !s.tags.every(positive) || typeof s.search_on_add !== 'boolean' || typeof s.is_4k !== 'boolean' || typeof s.tag_requests !== 'boolean' ||
    !isRequestDeletionMode(s.request_deletion) || typeof s.link_url !== 'string' || s.link_url.length > 512 || !text(s.version, 64) || !positive(s.revision) ||
    (s.kind === 'radarr' ? !MINIMUM_AVAILABILITY.some((o) => o.value === s.minimum_availability) : s.minimum_availability !== null) ||
    (s.kind === 'sonarr' ? !SERIES_TYPES.some((o) => o.value === s.series_type) || typeof s.season_folders !== 'boolean' : s.series_type !== null || s.season_folders !== null))
    throw Error('Invalid Arr app')
  return { id: s.id, kind: s.kind, name: s.name, url: s.url, key_set: true, is_default: s.is_default, enabled: s.enabled, quality_profile_id: s.quality_profile_id,
    metadata_profile_id: s.metadata_profile_id, root_folder: s.root_folder, tags: [...s.tags], minimum_availability: s.minimum_availability, series_type: s.series_type, season_folders: s.season_folders,
    search_on_add: s.search_on_add, is_4k: s.is_4k, tag_requests: s.tag_requests, request_deletion: s.request_deletion, link_url: s.link_url, version: s.version, revision: s.revision }
}

export function parseArrApps(value: unknown): ArrApp[] {
  const servers = (value as { apps?: unknown })?.apps
  if (!Array.isArray(servers) || servers.length > 1000) throw Error('Invalid Arr app list')
  const parsed = servers.map(parseArrApp)
  if (new Set(parsed.map((s) => s.id)).size !== parsed.length) throw Error('Repeated Arr app')
  return parsed
}

export function parseArrInspection(value: unknown): ArrInspection {
  const v = value as ArrInspection
  if (!v || !text(v.version, 64) || !Array.isArray(v.quality_profiles) || !Array.isArray(v.metadata_profiles) || !Array.isArray(v.root_folders) || !Array.isArray(v.tags) ||
    ![...v.quality_profiles, ...v.metadata_profiles].every((p) => positive(p?.id) && text(p.name, 200)) ||
    !v.root_folders.every((f) => text(f?.path, 1024) && Number.isSafeInteger(f.free_space) && f.free_space >= 0) ||
    !v.tags.every((t) => positive(t?.id) && text(t.label, 200)))
    throw Error('Invalid Arr app test result')
  return {
    version: v.version,
    quality_profiles: v.quality_profiles.map((p) => ({ id: p.id, name: p.name })),
    metadata_profiles: v.metadata_profiles.map((p) => ({ id: p.id, name: p.name })),
    root_folders: v.root_folders.map((f) => ({ path: f.path, free_space: f.free_space })),
    tags: v.tags.map((t) => ({ id: t.id, label: t.label })),
  }
}

export const emptyArrValues = (first: boolean): ArrAppValues => ({
  name: '', url: '', api_key: '', is_default: first, enabled: true, quality_profile_id: null, metadata_profile_id: null, root_folder: '', tags: [],
  minimum_availability: 'released', series_type: 'standard', season_folders: true, search_on_add: true, is_4k: false, tag_requests: false, request_deletion: 'mum', link_url: '',
})

export const arrValuesFromApp = (app: ArrApp): ArrAppValues => ({
  name: app.name, url: app.url, api_key: '', is_default: app.is_default, enabled: app.enabled, quality_profile_id: app.quality_profile_id || null,
  metadata_profile_id: app.metadata_profile_id || null,
  root_folder: app.root_folder, tags: [...app.tags], minimum_availability: app.minimum_availability ?? 'released',
  series_type: app.series_type ?? 'standard', season_folders: app.season_folders ?? true, search_on_add: app.search_on_add,
  is_4k: app.is_4k, tag_requests: app.tag_requests, request_deletion: app.request_deletion, link_url: app.link_url,
})

/** What the Connection tab edits: how MUM reaches the app, and whether it uses it. */
export type ArrConnection = { name: string; url: string; api_key: string; link_url: string; enabled: boolean }

export const arrConnectionOf = (app: ArrApp): ArrConnection => ({ name: app.name, url: app.url, api_key: '', link_url: app.link_url, enabled: app.enabled })

/** Whether the Connection form differs from what's saved; a typed key always counts. */
export const arrConnectionChanged = (app: ArrApp, form: ArrConnection) =>
  form.name.trim() !== app.name || normalArrURL(form.url) !== app.url || form.api_key !== '' || normalArrURL(form.link_url) !== app.link_url || form.enabled !== app.enabled

/** The saved app with the Connection form's values; its request settings stay as they are. */
export const withArrConnection = (app: ArrApp, form: ArrConnection): ArrAppValues => ({ ...arrValuesFromApp(app), ...form })

/**
 * A new app from the Add dialog: what Test found decides its first request
 * settings (the first quality profile, metadata profile and root folder), which
 * can be changed later. The first app of a kind takes that kind's requests. A
 * Lidarr app that offers none is added without them and takes no requests yet.
 */
export function newArrAppValues(kind: ArrKind, form: Pick<ArrConnection, 'name' | 'url' | 'api_key'>, inspection: ArrInspection, first: boolean): ArrAppValues {
  const profile = inspection.quality_profiles[0]
  const metadata = inspection.metadata_profiles[0]
  const folder = inspection.root_folders[0]
  const connection = { name: form.name, url: form.url, api_key: form.api_key }
  if (kind === 'lidarr' && !(profile && metadata && folder)) return { ...emptyArrValues(false), ...connection }
  if (!profile || !folder) throw Error('The app needs at least one quality profile and root folder.')
  return { ...emptyArrValues(first), ...connection, quality_profile_id: profile.id, metadata_profile_id: kind === 'lidarr' ? metadata.id : null, root_folder: folder.path }
}

/** Address without trailing slashes, as the server stores it. */
export const normalArrURL = (url: string) => url.trim().replace(/\/+$/, '')

/** A stored key is reused only at the stored address, so a new address needs the key again. */
export const arrKeyNeeded = (values: Pick<ArrAppValues, 'api_key' | 'url'>, app?: ArrApp) =>
  values.api_key === '' && (!app || normalArrURL(values.url) !== app.url)

/** Whether everything adding a title needs is chosen. */
export const requestSettingsChosen = (kind: ArrKind, v: Pick<ArrAppValues, 'quality_profile_id' | 'metadata_profile_id' | 'root_folder'>) =>
  v.quality_profile_id !== null && v.root_folder !== '' && (kind !== 'lidarr' || v.metadata_profile_id !== null)

/** The body for create or update; kind-specific fields only for their app. */
export function arrAppPayload(kind: ArrKind, values: ArrAppValues, app?: ArrApp) {
  const without = kind === 'lidarr' && !values.is_default && values.quality_profile_id === null && values.metadata_profile_id === null && values.root_folder === ''
  if (!(without || requestSettingsChosen(kind, values)) || arrKeyNeeded(values, app)) throw Error('Test the connection and choose the defaults first.')
  return {
    ...(app ? { revision: app.revision } : {}),
    kind,
    name: values.name.trim(),
    url: normalArrURL(values.url),
    api_key: values.api_key,
    is_default: values.is_default,
    enabled: values.enabled,
    quality_profile_id: values.quality_profile_id ?? 0,
    metadata_profile_id: values.metadata_profile_id ?? 0,
    root_folder: values.root_folder,
    tags: [...values.tags],
    minimum_availability: kind === 'radarr' ? values.minimum_availability : null,
    series_type: kind === 'sonarr' ? values.series_type : null,
    season_folders: kind === 'sonarr' ? values.season_folders : null,
    search_on_add: values.search_on_add,
    is_4k: values.is_4k,
    tag_requests: values.tag_requests,
    request_deletion: values.request_deletion,
    link_url: normalArrURL(values.link_url),
  }
}

export async function testArrConnection(kind: ArrKind, values: Pick<ArrAppValues, 'api_key' | 'url'>, app?: ArrApp): Promise<ArrInspection> {
  if (arrKeyNeeded(values, app)) throw Error('Enter the API key.')
  const { data } = await requestJson<{ data: unknown }>('/api/arr-apps/test', {
    method: 'POST',
    retryAuthentication: false,
    body: JSON.stringify({ kind, url: normalArrURL(values.url), api_key: values.api_key, ...(app ? { app_id: app.id } : {}) }),
  })
  return parseArrInspection(data)
}

/** Reads what a saved app offers, with its stored key. */
export const inspectArrApp = (app: ArrApp) => testArrConnection(app.kind, arrValuesFromApp(app), app)

export async function saveArrApp(kind: ArrKind, values: ArrAppValues, app?: ArrApp): Promise<ArrApp> {
  const { data } = await requestJson<{ data: { app: unknown } }>(app ? `/api/arr-apps/${app.id}` : '/api/arr-apps', {
    method: app ? 'PUT' : 'POST',
    retryAuthentication: false,
    body: JSON.stringify(arrAppPayload(kind, values, app)),
  })
  const saved = parseArrApp(data?.app)
  if (saved.kind !== kind || (app && saved.id !== app.id)) throw Error('Unexpected Arr app save result')
  return saved
}

export async function deleteArrApp(app: ArrApp): Promise<void> {
  await requestJson(`/api/arr-apps/${app.id}`, { method: 'DELETE', retryAuthentication: false, body: JSON.stringify({ revision: app.revision }) })
}

/** The address people open the app at: its link address, or the one MUM uses. */
export const arrOpenURL = (app: ArrApp) => app.link_url || app.url

/**
 * Turns an app's Takes requests switch on or off. Turning one on turns off
 * the other app of its type and quality; nothing is sent to the app.
 */
export async function setArrTakesRequests(app: ArrApp, on: boolean): Promise<ArrApp> {
  const { data } = await requestJson<{ data: { app: unknown } }>(`/api/arr-apps/${app.id}/requests`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision: app.revision, takes_requests: on }),
  })
  const saved = parseArrApp(data?.app)
  if (saved.id !== app.id) throw Error('Unexpected Arr app save result')
  return saved
}

/** One line on what MUM sends when it adds a title to this app. */
export function arrRequestSettingsSummary(app: ArrApp): string {
  const option = MINIMUM_AVAILABILITY.find((o) => o.value === app.minimum_availability)?.label ?? SERIES_TYPES.find((o) => o.value === app.series_type)?.label
  return [app.root_folder, option, app.kind === 'sonarr' && app.season_folders ? 'Season folders' : null,
    app.search_on_add ? 'Searches when added' : 'Doesn’t search when added'].filter(Boolean).join(' · ')
}

/** What an app's Requests row says: what it takes, and whether it takes it now. */
export const arrRequestsSummary = (app: ArrApp) => `${ARR_APPS[app.kind].requests}${app.is_4k ? ' in 4K' : ''} · ${app.enabled && app.is_default ? 'on' : 'off'}`

const asNamedServer = (app: ArrApp) => ({ id: app.id, server_nickname: app.name })

/** An Arr app's part of its page address: its name, or ~id when the name can't be used or another app shares it. */
export const arrAppSlug = (apps: readonly ArrApp[], app: ArrApp) => serverSettingsSlug(apps.map(asNamedServer), asNamedServer(app))

/** The page address part of the app with this ID, or undefined when it isn't in the list. */
export const arrAppSlugById = (apps: readonly ArrApp[], id: number) => {
  const app = apps.find((a) => a.id === id)
  return app ? arrAppSlug(apps, app) : undefined
}

/** The Arr app a page address names, if exactly one does. */
export const findArrApp = (apps: readonly ArrApp[], slug: string): ArrApp | undefined => {
  const found = findServerBySettingsSlug(apps.map(asNamedServer), slug)
  return found ? apps.find((app) => app.id === found.id) : undefined
}
