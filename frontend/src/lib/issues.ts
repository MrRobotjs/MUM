import { requestJson } from '../util/apiClient'

export type IssueKind = 'video' | 'audio' | 'subtitles' | 'other'
export type IssueStatus = 'open' | 'fixed' | 'wont_fix'

export const ISSUE_KINDS: Record<IssueKind, string> = { video: 'Video', audio: 'Audio', subtitles: 'Subtitles', other: 'Other' }
export const ISSUE_STATUS: Record<IssueStatus, string> = { open: 'Open', fixed: 'Fixed', wont_fix: 'Won’t fix' }
export const ISSUE_MESSAGE_MAX = 2000

/** A reported problem with a title on a media server. */
export type Issue = {
  id: number
  media_type: 'movie' | 'tv'
  tmdb_id: number
  title: string
  year: number | null
  poster_url: string | null
  kind: IssueKind
  season: number | null
  episode: number | null
  status: IssueStatus
  /** Who reported it. */
  reporter: string
  /** The signed-in person reported it. */
  mine: boolean
  posts: number
  last_post_at: string
  revision: number
  created_at: string
  updated_at: string
}

export type IssuePostKind = 'message' | 'fixed' | 'wont_fix' | 'reopened'

/** One post in an issue's thread: a message, or a status change. */
export type IssuePost = {
  id: number
  kind: IssuePostKind
  body: string | null
  /** Null once the author's account is gone. */
  author: string | null
  /** Written by an administrator. */
  staff: boolean
  mine: boolean
  created_at: string
}

export type IssueThread = { issue: Issue; posts: IssuePost[] }
export type IssuePage = { issues: Issue[]; next_before: number | null }

const id = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) > 0
const count = (v: unknown, min: number, max: number): v is number => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length <= max
const stamp = (v: unknown): v is string => text(v, 40) && v !== ''
const has = (map: object, v: unknown): boolean => typeof v === 'string' && Object.keys(map).includes(v)

export function parseIssue(value: unknown): Issue {
  const v = value as Issue
  if (!v || !id(v.id) || (v.media_type !== 'movie' && v.media_type !== 'tv') || !id(v.tmdb_id) || !text(v.title, 300) || v.title === '' ||
    (v.year !== null && !count(v.year, 1870, 2200)) || (v.poster_url !== null && !(text(v.poster_url, 1024) && v.poster_url.startsWith('/api/discover/images?'))) ||
    !has(ISSUE_KINDS, v.kind) || !has(ISSUE_STATUS, v.status) || !text(v.reporter, 300) || v.reporter === '' || typeof v.mine !== 'boolean' ||
    !count(v.posts, 0, 1_000_000) || !stamp(v.last_post_at) || !id(v.revision) || !stamp(v.created_at) || !stamp(v.updated_at) ||
    (v.media_type === 'movie' ? v.season !== null || v.episode !== null
      : (v.season !== null && !count(v.season, 0, 1000)) || (v.episode !== null && (v.season === null || !count(v.episode, 1, 10000)))))
    throw Error('Invalid issue')
  return { id: v.id, media_type: v.media_type, tmdb_id: v.tmdb_id, title: v.title, year: v.year, poster_url: v.poster_url, kind: v.kind,
    season: v.season, episode: v.episode, status: v.status, reporter: v.reporter, mine: v.mine, posts: v.posts, last_post_at: v.last_post_at,
    revision: v.revision, created_at: v.created_at, updated_at: v.updated_at }
}

export function parseIssuePage(value: unknown): IssuePage {
  const v = value as IssuePage
  if (!v || !Array.isArray(v.issues) || v.issues.length > 25 || (v.next_before !== null && !id(v.next_before))) throw Error('Invalid issues')
  return { issues: v.issues.map(parseIssue), next_before: v.next_before }
}

const POST_KINDS: Record<IssuePostKind, true> = { message: true, fixed: true, wont_fix: true, reopened: true }

function parsePost(value: unknown): IssuePost {
  const p = value as IssuePost
  if (!p || !id(p.id) || !has(POST_KINDS, p.kind) || (p.body !== null && (!text(p.body, ISSUE_MESSAGE_MAX) || p.body === '')) ||
    (p.kind === 'message' && p.body === null) || (p.author !== null && !text(p.author, 300)) || typeof p.staff !== 'boolean' ||
    typeof p.mine !== 'boolean' || !stamp(p.created_at))
    throw Error('Invalid issue post')
  return { id: p.id, kind: p.kind, body: p.body, author: p.author, staff: p.staff, mine: p.mine, created_at: p.created_at }
}

export function parseIssueThread(value: unknown): IssueThread {
  const v = value as IssueThread
  if (!v || !Array.isArray(v.posts)) throw Error('Invalid issue')
  return { issue: parseIssue(v.issue), posts: v.posts.map(parsePost) }
}

/** Which part of a show the issue is about; null for a movie. */
export function issueWhere(issue: Pick<Issue, 'media_type' | 'season' | 'episode'>): string | null {
  if (issue.media_type === 'movie') return null
  if (issue.season === null) return 'Whole show'
  const season = issue.season === 0 ? 'Specials' : `Season ${issue.season}`
  return issue.episode === null ? season : `${season} · Episode ${issue.episode}`
}

const CHANGES: Record<Exclude<IssuePostKind, 'message'>, string> = { fixed: 'marked this fixed', wont_fix: 'marked this won’t fix', reopened: 'reopened this' }

/** The line a status change shows in the thread. */
export const postLine = (post: IssuePost) => (post.kind === 'message' ? post.body ?? '' : `${post.mine ? 'You' : post.author ?? 'Someone'} ${CHANGES[post.kind]}`)

/**
 * The statuses someone may move an issue to: administrators close an open
 * issue as fixed or won't fix and reopen a closed one; the reporter may mark
 * their own fixed or reopen it.
 */
export function statusActions(issue: Issue, staff: boolean): IssueStatus[] {
  if (!staff && !issue.mine) return []
  if (issue.status !== 'open') return ['open']
  return staff ? ['fixed', 'wont_fix'] : ['fixed']
}

export type IssueInput = { media_type: 'movie' | 'tv'; tmdb_id: number; tvdb_id?: number; kind: IssueKind; season?: number; episode?: number; message: string }

/** Whether a report can be sent; returns the problem, or null. */
export function issueInputProblem(input: IssueInput): string | null {
  const message = input.message.trim()
  if (message === '') return 'Describe the problem.'
  if ([...message].length > ISSUE_MESSAGE_MAX) return 'Keep it to 2,000 characters.'
  if (input.episode !== undefined && input.season === undefined) return 'Choose the season of that episode.'
  return null
}

export type IssueFilter = { scope?: 'mine' | 'all'; status?: 'open' | 'closed'; media_type?: 'movie' | 'tv'; tmdb_id?: number; before?: number }

export const issuesPath = (filter: IssueFilter = {}) => {
  const params = new URLSearchParams()
  for (const key of ['scope', 'status', 'media_type', 'tmdb_id', 'before'] as const) {
    const value = filter[key]
    if (value !== undefined) params.set(key, String(value))
  }
  const query = params.toString()
  return query ? `/api/issues?${query}` : '/api/issues'
}

/** The reporter's own open issue for the same problem, from a refused report. */
export function existingIssue(error: unknown): number | null {
  const e = error as { status?: unknown; payload?: { error?: { code?: unknown; details?: { issue_id?: unknown } } } } | null
  const issue = e?.status === 409 && e.payload?.error?.code === 'ISSUE_ALREADY_OPEN' ? e.payload.error.details?.issue_id : null
  return id(issue) ? issue : null
}

export const issuePath = (issue: number) => `/api/issues/${issue}`

export async function fetchIssuePage(path: string): Promise<IssuePage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseIssuePage(data)
}

export async function fetchIssueThread(path: string): Promise<IssueThread> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseIssueThread(data)
}

/** Reports a problem; returns the new issue's ID. */
export async function reportIssue(input: IssueInput): Promise<number> {
  const problem = issueInputProblem(input)
  if (problem) throw Error(problem)
  const { data } = await requestJson<{ data: { id: unknown } }>('/api/issues', { method: 'POST', retryAuthentication: false, body: JSON.stringify({ ...input, message: input.message.trim() }) })
  if (!id(data?.id)) throw Error('Invalid issue')
  return data.id
}

export async function replyToIssue(issue: number, message: string): Promise<void> {
  const trimmed = message.trim()
  if (trimmed === '' || [...trimmed].length > ISSUE_MESSAGE_MAX) throw Error('Write a reply of up to 2,000 characters.')
  await requestJson(`${issuePath(issue)}/posts`, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ message: trimmed }) })
}

export async function setIssueStatus(issue: Issue, status: IssueStatus): Promise<void> {
  await requestJson(`${issuePath(issue.id)}/status`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ status, revision: issue.revision }) })
}
