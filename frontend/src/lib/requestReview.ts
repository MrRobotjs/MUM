import { requestJson } from '../util/apiClient'
import { isArrKind, isRequestDeletionMode, type ArrKind, type RequestDeletionMode } from './arrApps'
import { parseMediaRequest, parseRequestedOptions, requestFilterParams, type MediaRequest, type AdvancedRequestApp, type RequestFilters, type RequestedOptions, type TitleRef } from './requests'

/** An account on the Requests page. */
export type RequestPerson = { uuid: string; name: string }

/** How Keep searching has looked for a request that was sent and hasn't arrived yet. */
export type RequestSearching = { sent_at: string; searches: number; last_searched_at: string | null
  /** Whether Keep searching is on for the server it was sent to. */
  keep_searching: boolean
  /** Sent 14 days ago or more and still not in a library. */
  still_searching: boolean }

/** Whether the Arr app has the files of a request that was sent. */
export type RequestArr = { kind: ArrKind; ready: boolean }

const REQUESTED_AGAIN = ['pending', 'approved', 'processing'] as const
export type RequestedAgain = typeof REQUESTED_AGAIN[number]

function parseRequestedAgain(value: unknown): RequestedAgain | null {
  if (value === null || value === undefined) return null
  const status = REQUESTED_AGAIN.find((s) => s === value)
  if (!status) throw Error('Invalid request')
  return status
}

/** A request as administrators see it: who asked and who decided. */
export type ReviewRequest = MediaRequest & { requested_by: RequestPerson; decided_by: RequestPerson | null; decided_at: string | null
  /** Why sending it to the Arr app failed, for a failed request. */
  failure: string | null
  /** How another open request for the same stands; a failed request can't be retried while there is one. */
  requested_again: RequestedAgain | null
  searching: RequestSearching | null
  arr: RequestArr | null
  /** The server settings chosen with the request, where approving with options starts. */
  options: RequestedOptions | null }

export type ReviewPage = { requests: ReviewRequest[]; next_before: number | null }

/** The status filters on the All requests tab, in order. */
export const REVIEW_FILTERS = ['all', 'pending', 'approved', 'searching', 'downloading', 'almost_ready', 'available', 'declined', 'failed'] as const
export type ReviewFilter = typeof REVIEW_FILTERS[number]
/** What the server calls the filters it names differently. */
const SERVER_STATUS: Partial<Record<ReviewFilter, string>> = { almost_ready: 'downloaded', available: 'completed' }

function parsePerson(value: unknown): RequestPerson {
  const v = value as RequestPerson
  if (!v || typeof v.uuid !== 'string' || !/^[0-9a-f-]{36}$/.test(v.uuid) || typeof v.name !== 'string' || v.name.length > 300)
    throw Error('Invalid account')
  return { uuid: v.uuid, name: v.name }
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
  if (typeof v !== 'object' || !isArrKind(v.kind) || typeof v.ready !== 'boolean') throw Error('Invalid request')
  return { kind: v.kind, ready: v.ready }
}

export function parseReviewRequest(value: unknown): ReviewRequest {
  const v = value as ReviewRequest
  const base = parseMediaRequest(v)
  if (!v || (v.decided_at !== null && !(typeof v.decided_at === 'string' && v.decided_at.length <= 64)) || (v.failure !== null && !(typeof v.failure === 'string' && v.failure.length <= 200)))
    throw Error('Invalid request')
  return { ...base, requested_by: parsePerson(v.requested_by), decided_by: v.decided_by === null ? null : parsePerson(v.decided_by), decided_at: v.decided_at, failure: v.failure, requested_again: parseRequestedAgain(v.requested_again),
    searching: parseSearching(v.searching), arr: parseArr(v.arr), options: parseRequestedOptions(v.options) }
}

export function parseReviewPage(value: unknown): ReviewPage {
  const v = value as ReviewPage
  if (!v || !Array.isArray(v.requests) || v.requests.length > 25 || (v.next_before !== null && !(Number.isSafeInteger(v.next_before) && v.next_before > 0)))
    throw Error('Invalid requests')
  return { requests: v.requests.map(parseReviewRequest), next_before: v.next_before }
}

export const reviewPath = (status: ReviewFilter, filters: RequestFilters = {}, before?: number | null) =>
  `/api/admin-requests?${new URLSearchParams({ status: SERVER_STATUS[status] ?? status, ...requestFilterParams(filters, before) })}`

/** Every request for one title, for its Manage panel. */
export const titleReviewPath = (title: TitleRef) =>
  `/api/admin-requests?${new URLSearchParams({ status: 'all', media_type: title.media_type, ...(title.media_type === 'album' ? { album_id: title.album_id } : { tmdb_id: String(title.tmdb_id) }) })}`

export async function fetchReviewPage(path: string): Promise<ReviewPage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseReviewPage(data)
}

export const REVIEW_SUMMARY_PATH = '/api/admin-requests/summary'

const tally = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0

/** What needs attention on Requests: pending requests, and those that couldn't be sent. */
export type RequestCounts = { pending: number; failed: number }

export async function fetchRequestCounts(path: string): Promise<RequestCounts> {
  const { data } = await requestJson<{ data?: { pending?: unknown; failed?: unknown } | null }>(path)
  if (!tally(data?.pending) || !tally(data.failed)) throw Error('Invalid summary')
  return { pending: data.pending, failed: data.failed }
}

/** The decline reason as the server takes it: trimmed, at most 500 characters, null when empty. */
export function declineReason(text: string): string | null {
  const reason = text.trim()
  return reason === '' ? null : reason
}

export const DECLINE_REASON_LIMIT = 500

/** What an administrator can change when approving: the server and how it adds the title. */
export type ApprovalOptions = { app_id: number; quality_profile_id: number | null; root_folder: string; tags: number[] }

/** The starting choices: the requester's on their chosen server, otherwise the server's own settings. What the server no longer offers falls back to its first profile or folder. */
export function approvalStart(server: AdvancedRequestApp, requested?: RequestedOptions | null): ApprovalOptions {
  const from = requested && requested.app_id === server.id ? requested : { ...server, tags: server.default_tags }
  return {
    app_id: server.id,
    quality_profile_id: server.quality_profiles.some((p) => p.id === from.quality_profile_id) ? from.quality_profile_id : server.quality_profiles[0]?.id ?? null,
    root_folder: server.root_folders.some((f) => f.path === from.root_folder) ? from.root_folder : server.root_folders[0]?.path ?? '',
    tags: from.tags.filter((tag) => server.tags.some((t) => t.id === tag)),
  }
}

/** Approves with the request settings of the app that takes requests, or with the options chosen. */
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

export type DecidedRequests = { done: number; failed: { request: ReviewRequest; reason: string }[] }

/** Decides on requests one after another; one that fails doesn't stop the rest. onSent gets how many were tried. */
export async function decideAll(requests: ReviewRequest[], decide: (request: ReviewRequest) => Promise<void>, onSent: (count: number) => void): Promise<DecidedRequests> {
  const result: DecidedRequests = { done: 0, failed: [] }
  for (const [i, request] of requests.entries()) {
    try {
      await decide(request)
      result.done++
    } catch (e) {
      result.failed.push({ request, reason: (e as Error).message })
    }
    onSent(i + 1)
  }
  return result
}

/** "3 requests approved.", or "2 approved, 1 couldn’t be approved. Dummy: This request changed." */
export function decidedLine({ done, failed }: DecidedRequests, approved: boolean): string {
  const word = approved ? 'approved' : 'declined'
  if (failed.length === 0) return `${done === 1 ? '1 request' : `${done} requests`} ${word}.`
  const reasons = failed.slice(0, 3).map(({ request, reason }) => `${request.title}: ${reason.replace(/[.\s]*$/, '')}.`)
  if (failed.length > 3) reasons.push(`And ${failed.length - 3} more.`)
  return `${done ? `${done} ${word}, ` : ''}${failed.length} couldn’t be ${word}. ${reasons.join(' ')}`
}

export type RequestDeletion = {
  revision: number
  created_at: string
  mode: RequestDeletionMode
  app_name: string
  action: 'movie' | 'seasons' | 'album' | ''
  can_remove: boolean
  blocked: boolean
  reason: string
  token: string
}

export async function fetchRequestDeletion(request: ReviewRequest, signal?: AbortSignal): Promise<RequestDeletion> {
  const { data } = await requestJson<{ data: RequestDeletion }>(`/api/admin-requests/${request.id}/deletion`, { signal, cache: 'no-store' })
  const expected = request.media_type === 'tv' ? 'seasons' : request.media_type
  if (!data || !isRequestDeletionMode(data.mode) || typeof data.blocked !== 'boolean' || typeof data.can_remove !== 'boolean' ||
    typeof data.app_name !== 'string' || typeof data.reason !== 'string' || typeof data.token !== 'string' || (!data.blocked && !data.token) ||
    (data.action !== '' && data.action !== expected) || (data.can_remove && (!data.action || !data.app_name)) ||
    (data.mode === 'both' && !data.can_remove && !data.blocked))
    throw Error('Invalid request deletion details.')
  if (data.revision !== request.revision || data.created_at !== request.created_at)
    throw Error('This request changed. Refresh the list before deleting it.')
  return data
}

export async function deleteRequest(request: ReviewRequest, deletion: RequestDeletion, chosen: boolean) {
  if (deletion.blocked || (deletion.mode === 'both' && !deletion.can_remove) ||
    request.revision !== deletion.revision || request.created_at !== deletion.created_at)
    throw Error('This request cannot be deleted.')
  const removeMedia = deletion.can_remove && (deletion.mode === 'both' || (deletion.mode === 'ask' && chosen))
  const { data } = await requestJson<{ data: { deleted: boolean } }>(`/api/admin-requests/${request.id}/delete`, {
    method: 'POST', retryAuthentication: false,
    body: JSON.stringify({ revision: deletion.revision, token: deletion.token, remove_media: removeMedia }),
  })
  if (data?.deleted !== true) throw Error('Couldn’t confirm deletion. Check the request list.')
}

/** The newest request that reached an Arr app, for each quality; its page in the app can be opened. */
export const sentRequests = (requests: ReviewRequest[]) => [false, true]
  .map((is4k) => requests.find((r) => r.is_4k === is4k && (r.status === 'processing' || r.status === 'completed')))
  .filter((r) => r !== undefined)

/** Where a sent request's title is in its Arr app; url is null when the app doesn't have it any more. */
export type RequestArrPage = { kind: ArrKind; app_name: string; url: string | null }

export const requestArrPagePath = (id: number) => `/api/admin-requests/${id}/arr-page`

export async function fetchRequestArrPage(path: string): Promise<RequestArrPage> {
  const { data } = await requestJson<{ data: RequestArrPage }>(path)
  if (!data || !isArrKind(data.kind) || typeof data.app_name !== 'string' || (data.url !== null && !(typeof data.url === 'string' && /^https?:\/\//.test(data.url))))
    throw Error('Invalid Arr app page')
  return { kind: data.kind, app_name: data.app_name, url: data.url }
}

/** The seasons a show's request asks for, as a line; null for a movie, an album or none. */
export function requestedSeasons(seasons: number[]): string | null {
  const numbered = seasons.filter((n) => n > 0)
  const parts = [numbered.length ? `Season${numbered.length > 1 ? 's' : ''} ${numbered.join(', ')}` : null, seasons.includes(0) ? 'Specials' : null].filter(Boolean)
  return parts.length ? parts.join(' and ') : null
}
