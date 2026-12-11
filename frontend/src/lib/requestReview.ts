import { requestJson } from '../util/apiClient'
import { parseMediaRequest, parseRequestedOptions, type MediaRequest, type RequestServerChoice, type RequestedOptions } from './requests'

/** An account on the admin Requests page. */
export type RequestPerson = { uuid: string; name: string; avatar_url: string | null }

/** How Keep searching has looked for a request that was sent and hasn't arrived yet. */
export type RequestSearching = { sent_at: string; searches: number; last_searched_at: string | null
  /** Whether Keep searching is on for the server it was sent to. */
  keep_searching: boolean
  /** Sent 14 days ago or more and still not in a library. */
  still_searching: boolean }

/** Whether Radarr or Sonarr has the files of a request that was sent. */
export type RequestArr = { kind: 'radarr' | 'sonarr'; ready: boolean }

/** A request as administrators see it: who asked and who decided. */
export type ReviewRequest = MediaRequest & { requested_by: RequestPerson; decided_by: RequestPerson | null; decided_at: string | null
  /** Why sending it to Radarr or Sonarr failed, for a failed request. */
  failure: string | null
  searching: RequestSearching | null
  arr: RequestArr | null
  /** The server settings chosen with the request, where approving with options starts. */
  options: RequestedOptions | null }

export type ReviewPage = { requests: ReviewRequest[]; next_before: number | null }

/** The status filters on the All requests tab, in order. */
export const REVIEW_FILTERS = ['all', 'pending', 'approved', 'processing', 'completed', 'declined', 'failed'] as const
export type ReviewFilter = typeof REVIEW_FILTERS[number]

function parsePerson(value: unknown): RequestPerson {
  const v = value as RequestPerson
  if (!v || typeof v.uuid !== 'string' || !/^[0-9a-f-]{36}$/.test(v.uuid) || typeof v.name !== 'string' || v.name.length > 300 ||
    (v.avatar_url !== null && !(typeof v.avatar_url === 'string' && v.avatar_url.startsWith('/api/') && v.avatar_url.length <= 2048)))
    throw Error('Invalid account')
  return { uuid: v.uuid, name: v.name, avatar_url: v.avatar_url }
}

const time = (v: unknown) => typeof v === 'string' && v.length <= 64 && Number.isFinite(Date.parse(v))

function parseSearching(value: unknown): RequestSearching | null {
  if (value === null || value === undefined) return null
  const v = value as RequestSearching
  if (typeof v !== 'object' || !time(v.sent_at) || !Number.isSafeInteger(v.searches) || v.searches < 0 || (v.last_searched_at !== null && !time(v.last_searched_at)) ||
    typeof v.keep_searching !== 'boolean' || typeof v.still_searching !== 'boolean')
    throw Error('Invalid request')
  return { sent_at: v.sent_at, searches: v.searches, last_searched_at: v.last_searched_at, keep_searching: v.keep_searching, still_searching: v.still_searching }
}

function parseArr(value: unknown): RequestArr | null {
  if (value === null || value === undefined) return null
  const v = value as RequestArr
  if (typeof v !== 'object' || (v.kind !== 'radarr' && v.kind !== 'sonarr') || typeof v.ready !== 'boolean') throw Error('Invalid request')
  return { kind: v.kind, ready: v.ready }
}

export function parseReviewRequest(value: unknown): ReviewRequest {
  const v = value as ReviewRequest
  const base = parseMediaRequest(v)
  if (!v || (v.decided_at !== null && !(typeof v.decided_at === 'string' && v.decided_at.length <= 64)) || (v.failure !== null && !(typeof v.failure === 'string' && v.failure.length <= 200)))
    throw Error('Invalid request')
  return { ...base, requested_by: parsePerson(v.requested_by), decided_by: v.decided_by === null ? null : parsePerson(v.decided_by), decided_at: v.decided_at, failure: v.failure,
    searching: parseSearching(v.searching), arr: parseArr(v.arr), options: parseRequestedOptions(v.options) }
}

export function parseReviewPage(value: unknown): ReviewPage {
  const v = value as ReviewPage
  if (!v || !Array.isArray(v.requests) || v.requests.length > 25 || (v.next_before !== null && !(Number.isSafeInteger(v.next_before) && v.next_before > 0)))
    throw Error('Invalid requests')
  return { requests: v.requests.map(parseReviewRequest), next_before: v.next_before }
}

export const reviewPath = (status: ReviewFilter, before?: number | null) =>
  `/api/admin-requests?${new URLSearchParams(before ? { status, before: String(before) } : { status })}`

/** Every request for one title, for its Manage panel. */
export const titleReviewPath = (title: Pick<MediaRequest, 'media_type' | 'tmdb_id'>) =>
  `/api/admin-requests?${new URLSearchParams({ status: 'all', media_type: title.media_type, tmdb_id: String(title.tmdb_id) })}`

export async function fetchReviewPage(path: string): Promise<ReviewPage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseReviewPage(data)
}

export const REVIEW_SUMMARY_PATH = '/api/admin-requests/summary'

const tally = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0

/** What waits for an administrator on Requests: pending requests. */
export async function fetchWaitingCount(path: string): Promise<number> {
  const { data } = await requestJson<{ data?: { pending?: unknown } }>(path)
  if (!tally(data?.pending)) throw Error('Invalid summary')
  return data.pending
}

/** The decline reason as the server takes it: trimmed, at most 500 characters, null when empty. */
export function declineReason(text: string): string | null {
  const reason = text.trim()
  return reason === '' ? null : reason
}

export const DECLINE_REASON_LIMIT = 500

/** What an administrator can change when approving: the server and how it adds the title. */
export type ApprovalOptions = { server_id: number; quality_profile_id: number | null; root_folder: string; tags: number[] }

/** The starting choices: the requester's on their chosen server, otherwise the server's own settings. What the server no longer offers falls back to its first profile or folder. */
export function approvalStart(server: RequestServerChoice, requested?: RequestedOptions | null): ApprovalOptions {
  const from = requested && requested.server_id === server.id ? requested : { ...server, tags: server.default_tags }
  return {
    server_id: server.id,
    quality_profile_id: server.quality_profiles.some((p) => p.id === from.quality_profile_id) ? from.quality_profile_id : server.quality_profiles[0]?.id ?? null,
    root_folder: server.root_folders.some((f) => f.path === from.root_folder) ? from.root_folder : server.root_folders[0]?.path ?? '',
    tags: from.tags.filter((tag) => server.tags.some((t) => t.id === tag)),
  }
}

/** Approves with the default server's settings, or with the options chosen. */
export async function approveRequest(request: Pick<ReviewRequest, 'id' | 'revision'>, options?: ApprovalOptions) {
  if (options && (options.quality_profile_id === null || options.root_folder === '')) throw Error('Choose a quality profile and a root folder.')
  await requestJson(`/api/admin-requests/${request.id}/approve`, { method: 'POST', retryAuthentication: false,
    body: JSON.stringify(options ? { revision: request.revision, options } : { revision: request.revision }) })
}

export async function retryRequest(request: Pick<ReviewRequest, 'id' | 'revision'>) {
  await requestJson(`/api/admin-requests/${request.id}/retry`, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ revision: request.revision }) })
}

export async function declineRequest(request: Pick<ReviewRequest, 'id' | 'revision'>, reason: string | null) {
  await requestJson(`/api/admin-requests/${request.id}/decline`, { method: 'POST', retryAuthentication: false,
    body: JSON.stringify(reason ? { revision: request.revision, reason } : { revision: request.revision }) })
}

/** A title's pending requests, standard before 4K, for View Request's menu. */
export const pendingRequests = (requests: ReviewRequest[]) =>
  requests.filter((r) => r.status === 'pending').sort((x, y) => Number(x.is_4k) - Number(y.is_4k))

/** A title's requests that Radarr or Sonarr reports a download for. */
export const titleDownloads = (requests: ReviewRequest[]) => requests.filter((r) => r.download !== null)

/** "Approve Request"; with both a standard and a 4K request pending, which one. */
export const decisionLabel = (verb: 'Approve' | 'Decline', request: Pick<ReviewRequest, 'is_4k'>, both: boolean) =>
  both ? `${verb} ${request.is_4k ? '4K' : 'Standard'} Request` : `${verb} Request`

/** The seasons a show's request asks for, as a line; null for a movie or none. */
export function requestedSeasons(seasons: number[]): string | null {
  const numbered = seasons.filter((n) => n > 0)
  const parts = [numbered.length ? `Season${numbered.length > 1 ? 's' : ''} ${numbered.join(', ')}` : null, seasons.includes(0) ? 'Specials' : null].filter(Boolean)
  return parts.length ? parts.join(' and ') : null
}
