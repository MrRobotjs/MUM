import { requestJson } from '../util/apiClient'
import type { DiscoverDetails, DiscoverMediaType, DiscoverRequestState, DiscoverTitle } from './discover'
import { albumId, type DiscoverAlbum } from './music'
import { parseAllowance, type RequestAllowance } from './requestLimits'

export type RequestStatus = 'pending' | 'approved' | 'declined' | 'processing' | 'failed' | 'completed'

export const REQUEST_STATUS_LABELS: Record<RequestStatus, string> = {
  pending: 'Pending approval',
  approved: 'Approved',
  declined: 'Declined',
  processing: 'Processing',
  failed: 'Failed',
  completed: 'Completed',
}

/** What can be requested: a movie, a show or an album. */
export type RequestMediaType = DiscoverMediaType | 'album'

/** Names a title: a movie or show by its TMDB ID, an album by its MusicBrainz ID. */
export type TitleRef = { media_type: DiscoverMediaType; tmdb_id: number } | { media_type: 'album'; album_id: string }

/** A show's TVDB ID lets Sonarr describe it when TMDB can't. */
export type DescribedTitleRef = TitleRef & { tvdb_id?: number | null }

/** Only what names a title, for requests to the server. */
export const titleRef = (t: TitleRef): TitleRef =>
  t.media_type === 'album' ? { media_type: 'album', album_id: t.album_id } : { media_type: t.media_type, tmdb_id: t.tmdb_id }

export const sameTitle = (a: TitleRef | null, b: TitleRef | null) =>
  a === null || b === null ? a === b : JSON.stringify(titleRef(a)) === JSON.stringify(titleRef(b))

/** "The Matrix (1999)", or "Blonde by Frank Ocean (2016)" for an album. */
export const titleName = (t: { title: string | null; artist?: string | null; year: number | null }) =>
  `${t.title ?? ''}${t.artist ? ` by ${t.artist}` : ''}${t.year ? ` (${t.year})` : ''}`

/** What the request button and window need to know about a title. */
export type RequestableTitle = DiscoverTitle | RequestableAlbum
export type RequestableAlbum = { media_type: 'album'; album_id: string; artist: string } &
  Pick<DiscoverTitle, 'title' | 'year' | 'availability' | 'request' | 'request_4k' | 'available_4k' | 'blocked'>

/** An album as something to request; albums have no 4K. */
export const requestableAlbum = (album: DiscoverAlbum): RequestableAlbum => ({ media_type: 'album', album_id: album.id, title: album.title, artist: album.artist, year: album.year,
  availability: album.availability, request: album.request, request_4k: null, available_4k: false, blocked: album.blocked })

/** What names a title in the server's answers, with the artist of an album when it's known. */
export type NamedTitle =
  { media_type: DiscoverMediaType; tmdb_id: number; album_id: null; artist: null } |
  { media_type: 'album'; tmdb_id: null; album_id: string; artist: string | null }

/** One of your requests. Mine is true when you made it; Following when you asked for the same title later. */
export type MediaRequest = NamedTitle & {
  id: number
  title: string
  year: number | null
  poster_url: string | null
  seasons: number[]
  /** A 4K request goes to the 4K app that takes requests and is separate from the standard one. */
  is_4k: boolean
  status: RequestStatus
  decline_reason: string | null
  mine: boolean
  following: boolean
  followers: number
  revision: number
  created_at: string
  updated_at: string
  /** What the Arr app is downloading for a sent request, when it said so lately. */
  download: RequestDownload | null
}

export type DownloadState = 'downloading' | 'queued' | 'stalled' | 'importing' | 'import_failed'

export type RequestDownload = {
  percent: number
  state: DownloadState
  /** When the downloads should finish, as the download client estimates. */
  eta: string | null
  /** Separate downloads; a season pack is one. */
  downloads: number
}

export type RequestPage = { requests: MediaRequest[]; next_before: number | null }

const STATUSES = Object.keys(REQUEST_STATUS_LABELS)
const id = (v: unknown, max = Number.MAX_SAFE_INTEGER): v is number => Number.isSafeInteger(v) && (v as number) > 0 && (v as number) <= max
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length <= max
const seasonList = (v: unknown): v is number[] => Array.isArray(v) && v.length <= 100 && v.every((n) => Number.isSafeInteger(n) && n >= 0 && n <= 1000)
const DOWNLOAD_STATES = ['downloading', 'queued', 'stalled', 'importing', 'import_failed']

function parseDownload(value: unknown): RequestDownload | null {
  if (value === null) return null
  const d = value as RequestDownload
  if (!d || !Number.isSafeInteger(d.percent) || d.percent < 0 || d.percent > 100 || !DOWNLOAD_STATES.includes(d.state) ||
    (d.eta !== null && !(text(d.eta, 64) && Number.isFinite(Date.parse(d.eta)))) || !id(d.downloads, 1000))
    throw Error('Invalid download')
  return { percent: d.percent, state: d.state, eta: d.eta, downloads: d.downloads }
}

function timeLeft(eta: string, now: number) {
  const minutes = Math.round((Date.parse(eta) - now) / 60000)
  if (minutes <= 0) return 'almost done'
  if (minutes < 60) return `about ${minutes} min left`
  if (minutes < 48 * 60) return `about ${Math.floor(minutes / 60)} h${minutes % 60 ? ` ${minutes % 60} min` : ''} left`
  return `about ${Math.round(minutes / 1440)} days left`
}

/** One line saying how far along a request's download is. */
export function describeDownload(d: RequestDownload, now = Date.now()) {
  switch (d.state) {
    case 'queued': return 'Queued in the download client'
    case 'stalled': return `Stalled at ${d.percent}%`
    case 'importing': return 'Downloaded, importing'
    case 'import_failed': return 'Downloaded, but the import failed'
  }
  const what = `Downloading ${d.downloads > 1 ? `${d.downloads} files, ` : ''}${d.percent}%`
  return d.eta ? `${what} · ${timeLeft(d.eta, now)}` : what
}

/** Reads which title an answer is about; throws when it doesn't name one. */
export function parseNamedTitle(v: { media_type: unknown; tmdb_id: unknown; album_id: unknown; artist: unknown }): NamedTitle {
  if (v.media_type === 'album' && v.tmdb_id === null && albumId(v.album_id) && (v.artist === null || text(v.artist, 300)))
    return { media_type: v.media_type, tmdb_id: null, album_id: v.album_id, artist: v.artist }
  if ((v.media_type === 'movie' || v.media_type === 'tv') && id(v.tmdb_id, 2147483648) && v.album_id === null && v.artist === null)
    return { media_type: v.media_type, tmdb_id: v.tmdb_id, album_id: null, artist: null }
  throw Error('Invalid title')
}

export function parseMediaRequest(value: unknown): MediaRequest {
  const v = value as MediaRequest
  if (!v || !id(v.id) || !text(v.title, 300) || v.title === '' ||
    (v.year !== null && !(Number.isSafeInteger(v.year) && v.year >= 1870 && v.year <= 2200)) ||
    (v.poster_url !== null && !(text(v.poster_url, 1024) && v.poster_url.startsWith('/api/discover/images?'))) ||
    !seasonList(v.seasons) || typeof v.is_4k !== 'boolean' || !STATUSES.includes(v.status) || (v.decline_reason !== null && !text(v.decline_reason, 500)) ||
    typeof v.mine !== 'boolean' || typeof v.following !== 'boolean' || !Number.isSafeInteger(v.followers) || v.followers < 0 || !id(v.revision) ||
    !text(v.created_at, 64) || !text(v.updated_at, 64) || v.download === undefined)
    throw Error('Invalid request')
  return { ...parseNamedTitle(v), id: v.id, title: v.title, year: v.year, poster_url: v.poster_url, seasons: [...v.seasons], is_4k: v.is_4k, status: v.status,
    decline_reason: v.decline_reason, mine: v.mine, following: v.following, followers: v.followers, revision: v.revision, created_at: v.created_at, updated_at: v.updated_at,
    download: parseDownload(v.download) }
}

export function parseRequestPage(value: unknown): RequestPage {
  const v = value as RequestPage
  if (!v || !Array.isArray(v.requests) || v.requests.length > 25 || (v.next_before !== null && !id(v.next_before))) throw Error('Invalid requests')
  return { requests: v.requests.map(parseMediaRequest), next_before: v.next_before }
}

/** The page of your requests before the given request ID; the first page without one. */
/** What a list of requests shows: a search, one type, and the oldest first instead of the newest. */
export type RequestFilters = { q?: string; type?: RequestMediaType; sort?: 'oldest' }

/** The filters and page as the server takes them. */
export const requestFilterParams = ({ q, type, sort }: RequestFilters, before?: number | null) => ({
  ...(q ? { search: q } : {}), ...(type ? { media_type: type } : {}), ...(sort ? { sort } : {}), ...(before ? { before: String(before) } : {}),
})

export const myRequestsPath = (filters: RequestFilters = {}, before?: number | null) => `/api/requests?${new URLSearchParams({ scope: 'mine', ...requestFilterParams(filters, before) })}`

export async function fetchRequestPage(path: string): Promise<RequestPage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseRequestPage(data)
}

/** A show's TVDB ID lets Sonarr describe it when TMDB can't; is_4k asks for the 4K app. */
export type RequestInput = ({ media_type: 'movie'; tmdb_id: number }
  | { media_type: 'album'; album_id: string }
  | { media_type: 'tv'; tmdb_id: number; tvdb_id?: number; seasons: number[] }
  | { media_type: 'tv'; tmdb_id: number; tvdb_id?: number; all_seasons: true }) & { is_4k?: true; on_behalf_of?: string; ignore_limit?: true; options?: RequestedOptions }

/** The server and how it adds the title, chosen with Advanced Requests or when approving. */
export type RequestedOptions = { app_id: number; quality_profile_id: number; root_folder: string; tags: number[] }

/** Chosen server settings; null when absent. */
export function parseRequestedOptions(value: unknown): RequestedOptions | null {
  if (value === null || value === undefined) return null
  const o = value as RequestedOptions
  if (!o || typeof o !== 'object' || !id(o.app_id) || !id(o.quality_profile_id) || !text(o.root_folder, 1024) || o.root_folder === '' ||
    !Array.isArray(o.tags) || o.tags.length > 20 || !o.tags.every((t) => id(t)))
    throw Error('Invalid options')
  return { app_id: o.app_id, quality_profile_id: o.quality_profile_id, root_folder: o.root_folder, tags: [...o.tags] }
}

/** An Arr app a request can go to: what it offers and its own settings. */
export type AdvancedRequestApp = {
  id: number
  name: string
  is_default: boolean
  quality_profiles: { id: number; name: string }[]
  root_folders: { path: string; free_space: number }[]
  tags: { id: number; label: string }[]
  quality_profile_id: number
  root_folder: string
  default_tags: number[]
}

const MAX_CHOICES = 500

export function parseAdvancedRequests(value: unknown): AdvancedRequestApp[] {
  const apps = (value as { apps: unknown } | null)?.apps
  if (!Array.isArray(apps) || apps.length > 50) throw Error('Invalid apps')
  return apps.map((raw) => {
    const s = raw as AdvancedRequestApp
    const list = (v: unknown) => Array.isArray(v) && v.length <= MAX_CHOICES
    if (!s || !id(s.id) || !text(s.name, 200) || s.name === '' || typeof s.is_default !== 'boolean' || !id(s.quality_profile_id) || !text(s.root_folder, 1024) ||
      !list(s.quality_profiles) || !s.quality_profiles.every((p) => p && id(p.id) && text(p.name, 300)) ||
      !list(s.root_folders) || !s.root_folders.every((f) => f && text(f.path, 1024) && f.path !== '' && Number.isSafeInteger(f.free_space) && f.free_space >= 0) ||
      !list(s.tags) || !s.tags.every((t) => t && id(t.id) && text(t.label, 300)) ||
      !Array.isArray(s.default_tags) || s.default_tags.length > 20 || !s.default_tags.every((t) => id(t)))
      throw Error('Invalid server')
    return {
      id: s.id, name: s.name, is_default: s.is_default,
      quality_profiles: s.quality_profiles.map((p) => ({ id: p.id, name: p.name })),
      root_folders: s.root_folders.map((f) => ({ path: f.path, free_space: f.free_space })),
      tags: s.tags.map((t) => ({ id: t.id, label: t.label })),
      quality_profile_id: s.quality_profile_id, root_folder: s.root_folder, default_tags: [...s.default_tags],
    }
  })
}

export const advancedRequestsPath = (kind: RequestMediaType, fourK: boolean) =>
  `/api/requests/advanced?${new URLSearchParams({ media_type: kind, is_4k: fourK ? '1' : '0' })}`

export async function fetchAdvancedRequests(path: string): Promise<AdvancedRequestApp[]> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseAdvancedRequests(data)
}

/** A server's own settings as the starting choice; what it no longer offers falls back to its first profile or folder. */
export function optionsStart(server: AdvancedRequestApp): RequestedOptions {
  return {
    app_id: server.id,
    quality_profile_id: server.quality_profiles.some((p) => p.id === server.quality_profile_id) ? server.quality_profile_id : server.quality_profiles[0]?.id ?? server.quality_profile_id,
    root_folder: server.root_folders.some((f) => f.path === server.root_folder) ? server.root_folder : server.root_folders[0]?.path ?? server.root_folder,
    tags: server.default_tags.filter((tag) => server.tags.some((t) => t.id === tag)),
  }
}

const sameOptions = (a: RequestedOptions, b: RequestedOptions) => a.app_id === b.app_id && a.quality_profile_id === b.quality_profile_id &&
  a.root_folder === b.root_folder && a.tags.length === b.tags.length && a.tags.every((t) => b.tags.includes(t))

/**
 * What Advanced Requests offers: the choice in force (what was chosen, or the
 * app's own request settings; a choice for an app no longer offered
 * starts over, and a profile, folder or tag it no longer offers falls back to
 * its own settings), its app, which fields have more than one option
 * (tags: any), whether there is anything to choose at all, and whether the
 * choice differs from what the app that takes requests would do anyway.
 */
export function advancedRequestChoices(servers: AdvancedRequestApp[], chosen: RequestedOptions | null) {
  const first = servers.find((s) => s.is_default) ?? servers[0]
  const server = servers.find((s) => s.id === chosen?.app_id) ?? first
  const start = server ? optionsStart(server) : null
  const options = chosen && start && server && chosen.app_id === server.id ? {
    app_id: server.id,
    quality_profile_id: server.quality_profiles.some((p) => p.id === chosen.quality_profile_id) ? chosen.quality_profile_id : start.quality_profile_id,
    root_folder: server.root_folders.some((f) => f.path === chosen.root_folder) ? chosen.root_folder : start.root_folder,
    tags: chosen.tags.filter((tag) => server.tags.some((t) => t.id === tag)),
  } : start
  const plain = first ? optionsStart(first) : null
  const changed = options !== null && plain !== null && !sameOptions(options, plain)
  const fields = {
    server: servers.length > 1,
    profile: (server?.quality_profiles.length ?? 0) > 1,
    folder: (server?.root_folders.length ?? 0) > 1,
    tags: (server?.tags.length ?? 0) > 0,
  }
  return { options, server, fields, shown: Boolean(server) && Object.values(fields).some(Boolean), changed }
}

/** Whether requests of this kind and quality made by this account are approved straight away. */
export const autoApproves = (hasPermission: (name: string) => boolean, kind: RequestMediaType, fourK: boolean) =>
  hasPermission(`auto_approve_${fourK ? '4k_' : ''}${PERMISSION_WORDS[kind]}`)

/** How permissions name each type of request. */
const PERMISSION_WORDS: Record<RequestMediaType, string> = { movie: 'movies', tv: 'series', album: 'music' }

/** Someone you can request for: they could request the title themselves. */
export type Requester = { uuid: string; name: string; allowance: RequestAllowance }

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
const MAX_REQUESTERS = 20

export function parseRequesters(value: unknown): Requester[] {
  const people = (value as { people: unknown } | null)?.people
  if (!Array.isArray(people) || people.length > MAX_REQUESTERS) throw Error('Invalid people')
  return people.map((raw) => {
    const p = raw as Requester
    if (!p || typeof p.uuid !== 'string' || !UUID.test(p.uuid) || !text(p.name, 300) || p.name === '') throw Error('Invalid person')
    return { uuid: p.uuid, name: p.name, allowance: parseAllowance(p.allowance) }
  })
}

/** People whose name matches search who could request this kind of title, in 4K or not. */
export const requestersPath = (kind: RequestMediaType, fourK: boolean, search: string) =>
  `/api/requests/requesters?${new URLSearchParams({ media_type: kind, is_4k: fourK ? '1' : '0', search: search.trim() })}`

export async function fetchRequesters(path: string): Promise<Requester[]> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseRequesters(data)
}

/** Seasons nobody has on a media server or has asked for yet (in 4K, not in 4K): what a new request can ask for. */
export const openSeasons = (details: Pick<DiscoverDetails, 'seasons' | 'request' | 'request_4k'>, fourK = false) =>
  seasonChoices(details, fourK).filter((c) => c.state === 'open').map((c) => c.season_number)

/** The request you send for someone else; null until a show has seasons picked. ignoreLimit is for administrators. */
export function behalfInput(title: { media_type: DiscoverMediaType; tmdb_id: number; tvdb_id: number | null } | { media_type: 'album'; album_id: string }, seasons: number[], user: string,
  { fourK = false, ignoreLimit = false }: { fourK?: boolean; ignoreLimit?: boolean } = {}): RequestInput | null {
  const extra = { on_behalf_of: user, ...(fourK ? { is_4k: true as const } : {}), ...(ignoreLimit ? { ignore_limit: true as const } : {}) }
  if (title.media_type === 'album') return { media_type: 'album', album_id: title.album_id, ...extra }
  if (title.media_type === 'movie') return { media_type: 'movie', tmdb_id: title.tmdb_id, ...extra }
  if (seasons.length === 0) return null
  return { media_type: 'tv', tmdb_id: title.tmdb_id, ...(title.tvdb_id ? { tvdb_id: title.tvdb_id } : {}), seasons, ...extra }
}

/** Requests a title. Created is false when the request joined one someone else made. */
export async function createRequest(input: RequestInput): Promise<MediaRequest[]> {
  const { data } = await requestJson<{ data?: { requests?: unknown } }>('/api/requests', { method: 'POST', retryAuthentication: false, body: JSON.stringify(input) })
  if (!data || !Array.isArray(data.requests) || data.requests.length === 0) throw Error('Invalid response')
  return data.requests.map(parseMediaRequest)
}

/** A title and quality whose open requests you follow or leave. */
export type FollowInput = TitleRef & { is_4k: boolean }

/** Follow someone else's open requests for a title: their notices, without making a request. */
export async function followRequest(input: FollowInput): Promise<void> {
  await requestJson('/api/requests/follow', { method: 'POST', retryAuthentication: false, body: JSON.stringify(input) })
}

export async function unfollowRequest(input: FollowInput): Promise<void> {
  await requestJson('/api/requests/unfollow', { method: 'POST', retryAuthentication: false, body: JSON.stringify(input) })
}

/** Follow is offered on someone else's open request, to people who could request the title. */
export const canFollow = (state: DiscoverRequestState | null, allowed: boolean) => Boolean(state) && allowed && !state!.mine && !state!.following

export type CancelOutcome = 'cancelled' | 'unfollowed'

export async function cancelRequest(request: Pick<MediaRequest, 'id'>): Promise<CancelOutcome> {
  const { data } = await requestJson<{ data?: { outcome?: unknown } }>(`/api/requests/${request.id}`, { method: 'DELETE', retryAuthentication: false })
  const outcome = data?.outcome
  if (outcome !== 'cancelled' && outcome !== 'unfollowed') throw Error('Invalid response')
  return outcome
}

/** A follower can leave a request at any time; the account that made it can cancel it only while it's pending. */
export const canWithdraw = (request: Pick<MediaRequest, 'following' | 'status'>) => request.following || request.status === 'pending'

/** How many people follow a request besides the one who made it. */
export const describeFollowers = (followers: number) => (followers === 1 ? '1 more person wants it' : `${followers} more people want it`)

/** What the confirmation says after Cancel or Leave. */
export const CANCEL_MESSAGES: Record<CancelOutcome, string> = {
  cancelled: 'Request cancelled.',
  unfollowed: 'You left the request.',
}

/** "Seasons 1, 2 and 4", "Season 1 and Specials" or "Specials". */
export function describeRequestedSeasons(seasons: number[]) {
  const regular = seasons.filter((n) => n > 0).map(String)
  const join = (parts: string[]) => (parts.length === 1 ? parts[0] : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`)
  const parts = regular.length ? [`${regular.length === 1 ? 'Season' : 'Seasons'} ${join(regular)}`] : []
  if (seasons.includes(0)) parts.push('Specials')
  return parts.length ? parts.join(' and ') : null
}

export type SeasonChoice = { season_number: number; name: string; episode_count: number; state: 'available' | 'requested' | 'open' }

/** Every season with whether it's on a media server, already requested or still open to request, in standard quality or in 4K. */
export function seasonChoices(details: Pick<DiscoverDetails, 'seasons' | 'request' | 'request_4k'>, fourK = false): SeasonChoice[] {
  const requested = new Set((fourK ? details.request_4k : details.request)?.seasons ?? [])
  return details.seasons.map((s) => ({ season_number: s.season_number, name: s.name, episode_count: s.episode_count,
    state: (fourK ? s.available_4k : s.available) ? 'available' : requested.has(s.season_number) ? 'requested' : 'open' }))
}

/** The poster badge for a title someone has requested; null when nobody has. */
export function requestBadge(title: Pick<DiscoverTitle, 'request'>) {
  const state = title.request
  if (!state) return null
  return state.status === 'pending' ? 'Requested' : REQUEST_STATUS_LABELS[state.status]
}

/** The permission this account needs to request this kind of title; 4K needs its own as well. */
export const requestPermission = (kind: RequestMediaType, fourK = false) => `request_${fourK ? '4k_' : ''}${PERMISSION_WORDS[kind]}`
