import { requestJson } from '../util/apiClient'
import type { DiscoverDetails, DiscoverMediaType, DiscoverTitle } from './discover'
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

/** One of your requests. Mine is true when you made it; Following when you asked for the same title later. */
export type MediaRequest = {
  id: number
  media_type: DiscoverMediaType
  tmdb_id: number
  title: string
  year: number | null
  poster_url: string | null
  seasons: number[]
  /** A 4K request goes to the default 4K server and is separate from the standard one. */
  is_4k: boolean
  status: RequestStatus
  decline_reason: string | null
  mine: boolean
  following: boolean
  followers: number
  revision: number
  created_at: string
  updated_at: string
  /** What Radarr or Sonarr is downloading for a sent request, when it said so lately. */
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

export function parseMediaRequest(value: unknown): MediaRequest {
  const v = value as MediaRequest
  if (!v || !id(v.id) || (v.media_type !== 'movie' && v.media_type !== 'tv') || !id(v.tmdb_id, 2147483648) || !text(v.title, 300) || v.title === '' ||
    (v.year !== null && !(Number.isSafeInteger(v.year) && v.year >= 1870 && v.year <= 2200)) ||
    (v.poster_url !== null && !(text(v.poster_url, 1024) && v.poster_url.startsWith('/api/discover/images?'))) ||
    !seasonList(v.seasons) || typeof v.is_4k !== 'boolean' || !STATUSES.includes(v.status) || (v.decline_reason !== null && !text(v.decline_reason, 500)) ||
    typeof v.mine !== 'boolean' || typeof v.following !== 'boolean' || !Number.isSafeInteger(v.followers) || v.followers < 0 || !id(v.revision) ||
    !text(v.created_at, 64) || !text(v.updated_at, 64) || v.download === undefined)
    throw Error('Invalid request')
  return { id: v.id, media_type: v.media_type, tmdb_id: v.tmdb_id, title: v.title, year: v.year, poster_url: v.poster_url, seasons: [...v.seasons], is_4k: v.is_4k, status: v.status,
    decline_reason: v.decline_reason, mine: v.mine, following: v.following, followers: v.followers, revision: v.revision, created_at: v.created_at, updated_at: v.updated_at,
    download: parseDownload(v.download) }
}

export function parseRequestPage(value: unknown): RequestPage {
  const v = value as RequestPage
  if (!v || !Array.isArray(v.requests) || v.requests.length > 25 || (v.next_before !== null && !id(v.next_before))) throw Error('Invalid requests')
  return { requests: v.requests.map(parseMediaRequest), next_before: v.next_before }
}

/** The page of your requests before the given request ID; the first page without one. */
export const myRequestsPath = (before?: number | null) => `/api/requests?${new URLSearchParams(before ? { scope: 'mine', before: String(before) } : { scope: 'mine' })}`

export async function fetchRequestPage(path: string): Promise<RequestPage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseRequestPage(data)
}

/** A show's TVDB ID lets Sonarr describe it when TMDB can't; is_4k asks for the 4K server. */
export type RequestInput = ({ media_type: 'movie'; tmdb_id: number }
  | { media_type: 'tv'; tmdb_id: number; tvdb_id?: number; seasons: number[] }
  | { media_type: 'tv'; tmdb_id: number; tvdb_id?: number; all_seasons: true }) & { is_4k?: true; on_behalf_of?: string; ignore_limit?: true }

/** Someone you can request for: they could request the title themselves. */
export type Requester = { uuid: string; name: string; avatar_url: string | null; allowance: RequestAllowance }

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
const MAX_REQUESTERS = 20

export function parseRequesters(value: unknown): Requester[] {
  const people = (value as { people: unknown } | null)?.people
  if (!Array.isArray(people) || people.length > MAX_REQUESTERS) throw Error('Invalid people')
  return people.map((raw) => {
    const p = raw as Requester
    if (!p || typeof p.uuid !== 'string' || !UUID.test(p.uuid) || !text(p.name, 300) || p.name === '' ||
      (p.avatar_url !== null && !(text(p.avatar_url, 1024) && p.avatar_url.startsWith('/api/'))))
      throw Error('Invalid person')
    return { uuid: p.uuid, name: p.name, avatar_url: p.avatar_url, allowance: parseAllowance(p.allowance) }
  })
}

/** People whose name matches search who could request this kind of title, in 4K or not. */
export const requestersPath = (kind: DiscoverMediaType, fourK: boolean, search: string) =>
  `/api/requests/requesters?${new URLSearchParams({ media_type: kind, is_4k: fourK ? '1' : '0', search: search.trim() })}`

export async function fetchRequesters(path: string): Promise<Requester[]> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseRequesters(data)
}

/** Seasons you can ask for on someone's behalf: any not on a media server yet (in 4K, not in 4K). Requested ones are joined. */
export const behalfSeasons = (details: Pick<DiscoverDetails, 'seasons' | 'request' | 'request_4k'>, fourK = false) =>
  seasonChoices(details, fourK).filter((c) => c.state !== 'available').map((c) => c.season_number)

/** What a request for someone takes from their limit: following an open request costs nothing. */
export function behalfCost(title: Pick<DiscoverTitle, 'media_type' | 'request' | 'request_4k'>, seasons: number[], fourK = false): number {
  const open = fourK ? title.request_4k : title.request
  if (title.media_type === 'movie') return open ? 0 : 1
  return seasons.filter((n) => !open?.seasons.includes(n)).length
}

/** The request you send for someone else; null until a show has seasons picked. ignoreLimit is for administrators. */
export function behalfInput(title: Pick<DiscoverTitle, 'media_type' | 'tmdb_id' | 'tvdb_id'>, seasons: number[], user: string,
  { fourK = false, ignoreLimit = false }: { fourK?: boolean; ignoreLimit?: boolean } = {}): RequestInput | null {
  const extra = { on_behalf_of: user, ...(fourK ? { is_4k: true as const } : {}), ...(ignoreLimit ? { ignore_limit: true as const } : {}) }
  if (title.media_type === 'movie') return { media_type: 'movie', tmdb_id: title.tmdb_id, ...extra }
  if (seasons.length === 0) return null
  return { media_type: 'tv', tmdb_id: title.tmdb_id, ...(title.tvdb_id ? { tvdb_id: title.tvdb_id } : {}), seasons, ...extra }
}

/** Requests a title. Created is false when the request joined one someone else made. */
export async function createRequest(input: RequestInput): Promise<{ requests: MediaRequest[]; created: boolean }> {
  const { data } = await requestJson<{ data?: { requests?: unknown; created?: unknown } }>('/api/requests', { method: 'POST', retryAuthentication: false, body: JSON.stringify(input) })
  if (!data || !Array.isArray(data.requests) || data.requests.length === 0 || typeof data.created !== 'boolean') throw Error('Invalid response')
  return { requests: data.requests.map(parseMediaRequest), created: data.created }
}

export type CancelOutcome = 'cancelled' | 'handed_over' | 'unfollowed'

export async function cancelRequest(request: Pick<MediaRequest, 'id'>): Promise<CancelOutcome> {
  const { data } = await requestJson<{ data?: { outcome?: unknown } }>(`/api/requests/${request.id}`, { method: 'DELETE', retryAuthentication: false })
  const outcome = data?.outcome
  if (outcome !== 'cancelled' && outcome !== 'handed_over' && outcome !== 'unfollowed') throw Error('Invalid response')
  return outcome
}

/** A follower can leave a request at any time; the account that made it can cancel it only while it's pending. */
export const canWithdraw = (request: Pick<MediaRequest, 'following' | 'status'>) => request.following || request.status === 'pending'

/** What the confirmation says after Cancel or Leave. */
export const CANCEL_MESSAGES: Record<CancelOutcome, string> = {
  cancelled: 'Request cancelled.',
  handed_over: 'Request cancelled. Others still want it, so it stays for them.',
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
export const requestPermission = (kind: DiscoverMediaType, fourK = false) =>
  fourK ? (kind === 'movie' ? 'request_4k_movies' : 'request_4k_series') : (kind === 'movie' ? 'request_movies' : 'request_series')
