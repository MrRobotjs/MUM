import { requestJson } from '../util/apiClient'
import { parseNamedTitle, titleRef, type DescribedTitleRef, type NamedTitle, type RequestFilters, type TitleRef } from './requests'

/** A title administrators blocked: nobody can request it and members don't see it. */
export type BlockedTitle = NamedTitle & {
  tvdb_id: number | null
  title: string
  year: number | null
  poster_url: string | null
  /** Why it was blocked, if the administrator said. */
  reason: string | null
  /** Who blocked it; null once that account is gone. */
  blocked_by: string | null
  created_at: string
  updated_at: string
}

export const BLOCKLIST_PATH = '/api/admin-requests/blocklist'
export const BLOCK_REASON_MAX = 200

const id = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) > 0 && (v as number) <= 2147483648
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length <= max
const filled = (v: unknown, max: number): v is string => text(v, max) && v !== ''
const stamp = (v: unknown): v is string => filled(v, 40)

function parseBlockedTitle(value: unknown): BlockedTitle {
  const v = value as BlockedTitle
  if (!v || (v.tvdb_id !== null && (v.media_type !== 'tv' || !id(v.tvdb_id))) ||
    !filled(v.title, 300) || (v.year !== null && !(Number.isSafeInteger(v.year) && v.year >= 1870 && v.year <= 2200)) ||
    (v.poster_url !== null && !(text(v.poster_url, 1024) && v.poster_url.startsWith('/api/discover/images?'))) ||
    (v.reason !== null && !filled(v.reason, BLOCK_REASON_MAX)) || (v.blocked_by !== null && !filled(v.blocked_by, 300)) || !stamp(v.created_at) || !stamp(v.updated_at))
    throw Error('Invalid blocked title')
  return { ...parseNamedTitle(v), tvdb_id: v.tvdb_id, title: v.title, year: v.year, poster_url: v.poster_url, reason: v.reason,
    blocked_by: v.blocked_by, created_at: v.created_at, updated_at: v.updated_at }
}

export function parseBlocklist(value: unknown): BlockedTitle[] {
  const v = value as { titles: unknown[] }
  if (!v || !Array.isArray(v.titles) || v.titles.length > 2000) throw Error('Invalid blocklist')
  return v.titles.map(parseBlockedTitle)
}

/** The blocked titles a search and type leave, in the order asked for; the server lists the newest first. */
export function filterBlocklist(titles: BlockedTitle[], { q, type, sort }: RequestFilters): BlockedTitle[] {
  const words = q?.toLowerCase()
  const shown = titles.filter((t) => (!type || t.media_type === type) && (!words || [t.title, t.artist, t.blocked_by].some((v) => v?.toLowerCase().includes(words))))
  return sort === 'oldest' ? shown.reverse() : shown
}

/** Whether a block reason can be sent; returns the problem, or null. */
export const blockReasonProblem = (reason: string): string | null =>
  [...reason.trim()].length > BLOCK_REASON_MAX ? 'Keep the reason to 200 characters.' : null

export const unblockPath = (title: TitleRef) => `${BLOCKLIST_PATH}/${title.media_type}/${title.media_type === 'album' ? title.album_id : title.tmdb_id}`

export async function fetchBlocklist(path: string): Promise<BlockedTitle[]> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseBlocklist(data)
}

/** Blocks a title; returns how many pending requests were declined. */
export async function blockTitle(title: DescribedTitleRef, reason: string): Promise<number> {
  const problem = blockReasonProblem(reason)
  if (problem) throw Error(problem)
  const { data } = await requestJson<{ data?: { declined?: unknown } }>(BLOCKLIST_PATH, { method: 'PUT', retryAuthentication: false,
    body: JSON.stringify({ ...titleRef(title), ...(title.tvdb_id ? { tvdb_id: title.tvdb_id } : {}), reason: reason.trim() }) })
  const declined = data?.declined
  if (!Number.isSafeInteger(declined) || (declined as number) < 0) throw Error('Invalid answer')
  return declined as number
}

export async function unblockTitle(title: TitleRef): Promise<void> {
  await requestJson(unblockPath(title), { method: 'DELETE', retryAuthentication: false })
}
