import { requestJson } from '../util/apiClient'
import { parseMediaRequest, type MediaRequest } from './requests'

/** An account on the admin Requests page. */
export type RequestPerson = { uuid: string; name: string; avatar_url: string | null }

/** A request as administrators see it: who asked and who decided. */
export type ReviewRequest = MediaRequest & { requested_by: RequestPerson; decided_by: RequestPerson | null; decided_at: string | null }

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

export function parseReviewRequest(value: unknown): ReviewRequest {
  const v = value as ReviewRequest
  const base = parseMediaRequest(v)
  if (!v || (v.decided_at !== null && !(typeof v.decided_at === 'string' && v.decided_at.length <= 64))) throw Error('Invalid request')
  return { ...base, requested_by: parsePerson(v.requested_by), decided_by: v.decided_by === null ? null : parsePerson(v.decided_by), decided_at: v.decided_at }
}

export function parseReviewPage(value: unknown): ReviewPage {
  const v = value as ReviewPage
  if (!v || !Array.isArray(v.requests) || v.requests.length > 25 || (v.next_before !== null && !(Number.isSafeInteger(v.next_before) && v.next_before > 0)))
    throw Error('Invalid requests')
  return { requests: v.requests.map(parseReviewRequest), next_before: v.next_before }
}

export const reviewPath = (status: ReviewFilter, before?: number | null) =>
  `/api/admin-requests?${new URLSearchParams(before ? { status, before: String(before) } : { status })}`

export async function fetchReviewPage(path: string): Promise<ReviewPage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseReviewPage(data)
}

export const REVIEW_SUMMARY_PATH = '/api/admin-requests/summary'

export async function fetchPendingCount(path: string): Promise<number> {
  const { data } = await requestJson<{ data?: { pending?: unknown } }>(path)
  const pending = data?.pending
  if (!Number.isSafeInteger(pending) || (pending as number) < 0) throw Error('Invalid summary')
  return pending as number
}

/** The decline reason as the server takes it: trimmed, at most 500 characters, null when empty. */
export function declineReason(text: string): string | null {
  const reason = text.trim()
  return reason === '' ? null : reason
}

export const DECLINE_REASON_LIMIT = 500

export async function approveRequest(request: Pick<ReviewRequest, 'id' | 'revision'>) {
  await requestJson(`/api/admin-requests/${request.id}/approve`, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ revision: request.revision }) })
}

export async function declineRequest(request: Pick<ReviewRequest, 'id' | 'revision'>, reason: string | null) {
  await requestJson(`/api/admin-requests/${request.id}/decline`, { method: 'POST', retryAuthentication: false,
    body: JSON.stringify(reason ? { revision: request.revision, reason } : { revision: request.revision }) })
}
