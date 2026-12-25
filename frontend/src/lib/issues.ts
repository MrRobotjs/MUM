import type { RoleBadgeRole } from '@/components/common/Badge'
import { requestJson } from '../util/apiClient'
import { parseNamedTitle, titleRef, type RequestMediaType, type TitleRef } from './requests'

export type TitleIssueKind = 'video' | 'audio' | 'subtitles' | 'other'
export type GeneralIssueKind = 'playback' | 'connection' | 'account' | 'requests' | 'other'
export type IssueKind = TitleIssueKind | GeneralIssueKind
export type IssueProgress = 'backlog' | 'todo' | 'in_progress' | 'in_review'
export const ISSUE_PROGRESS: Record<IssueProgress, string> = { backlog: 'Backlog', todo: 'Todo', in_progress: 'In progress', in_review: 'In review' }
export type IssueStatus = 'open' | 'fixed' | 'not_planned' | 'duplicate'
export type IssueCloseReason = 'fixed' | 'not_planned' | 'duplicate'
export const issueCloseLabel = (reason: IssueCloseReason | null): string => reason === null ? 'Close issue' : reason === 'fixed' ? 'Close as done' : reason === 'not_planned' ? 'Close as not planned' : 'Close as duplicate'
export type IssueVisibility = 'public' | 'private'

export const ISSUE_KINDS: Record<IssueKind, string> = {
  video: 'Video', audio: 'Audio', subtitles: 'Subtitles', playback: 'Playback', connection: 'Can’t connect',
  account: 'Account or sign-in', requests: 'Requests', other: 'Other',
}
const TITLE_KINDS: Record<RequestMediaType, TitleIssueKind[]> = {
  movie: ['video', 'audio', 'subtitles', 'other'], tv: ['video', 'audio', 'subtitles', 'other'], album: ['audio', 'other'],
}
const GENERAL_KINDS: GeneralIssueKind[] = ['playback', 'connection', 'account', 'requests', 'other']

/** The kinds of problem a type of title can have, or an issue without one. */
export const issueKinds = (about: RequestMediaType | null): IssueKind[] => (about ? TITLE_KINDS[about] : GENERAL_KINDS)

export const ISSUE_STATUS: Record<IssueStatus, string> = { open: 'Open', fixed: 'Fixed', not_planned: 'Not planned', duplicate: 'Duplicate' }
export const issueStatusLabel = (status: IssueStatus, progress: IssueProgress, duplicateOf: number | null): string =>
  status === 'duplicate' ? duplicateOf === null ? 'Duplicate' : `Duplicate of #${duplicateOf}`
    : status === 'not_planned' ? 'Not planned' : status === 'fixed' ? 'Closed' : ISSUE_PROGRESS[progress]
export const ISSUE_VISIBILITY: Record<IssueVisibility, string> = { public: 'Public', private: 'Private' }
export const ISSUE_MESSAGE_MAX = 2000
export const ISSUE_SUBJECT_MAX = 120

/** A reported problem: with a title on a media server, a server, or anything else. */
export type Issue = {
  id: number
  subject: string
  kind: IssueKind
  /** Public issues can be read by anyone who may view issues. */
  visibility: IssueVisibility
  /** The reporter's name is hidden from other members. */
  anonymous: boolean
  /** The title, when the issue is about one; all null otherwise. An album has
   * an album ID and artist, a movie or show a TMDB ID. */
  media_type: RequestMediaType | null
  tmdb_id: number | null
  album_id: string | null
  artist: string | null
  title: string | null
  year: number | null
  poster_url: string | null
  season: number | null
  episode: number | null
  /** The track an album's issue is about, by its disc and place on it; both null for the whole album. */
  disc: number | null
  track: number | null
  /** The server it names, if any. */
  server_id: number | null
  server: string | null
  service_type: string | null
  server_color: string | null
  status: IssueStatus
  progress: IssueProgress
  /** The issue this one was closed as a duplicate of, while that exists. */
  duplicate_of: number | null
  /** Who reported it, or "Anonymous". */
  reporter: string
  /** The signed-in person reported it. */
  mine: boolean
  /** The signed-in person may reply: its reporter, a Review Issues holder, or a follower of a public issue. */
  can_post: boolean
  conversation_locked: boolean
  /** People who said they have the problem too. */
  followers: number
  /** The signed-in person is one of them. */
  following: boolean
  /** The signed-in person may say they have it too. */
  can_follow: boolean
  posts: number
  last_post_at: string
  revision: number
  has_details_edits?: boolean
  created_at: string
  updated_at: string
}

export type IssuePostKind = 'message' | 'fixed' | 'not_planned' | 'reopened' | 'duplicate' | 'marked_duplicate' | 'unmarked_duplicate' | 'mentioned' | 'progress'

export type IssueReferenceSource = {
  id: number
  visibility: IssueVisibility
  subject: string | null
  status: IssueStatus
  progress: IssueProgress
}

export const issueReferenceLabel = ({ subject, visibility, id }: Pick<IssueReferenceSource, 'subject' | 'visibility' | 'id'>) =>
  `${subject ?? (visibility === 'private' ? 'Private Issue' : 'Issue')} #${id}`

/** One post in an issue's thread: a message, or a status change. */
export type IssuePost = {
  id: number
  kind: IssuePostKind
  body: string | null
  /** The issue a duplicate post names, while that exists. */
  duplicate_of: number | null
  duplicate_private?: boolean
  duplicate_subject?: string | null
  duplicate_status?: IssueStatus | null
  duplicate_progress?: IssueProgress | null
  duplicate_source?: IssueReferenceSource
  mention_source?: IssueReferenceSource
  mentioned_issues?: number[]
  /** Null once the author's account is gone. */
  author: string | null
  /** Written by the owner of MUM; hidden with an anonymous reporter. */
  owner: boolean
  /** The author's highest role, if they have one; hidden with an anonymous reporter. */
  role: RoleBadgeRole | null
  reporter: boolean
  /** Identifies consecutive posts by the same account within this thread. */
  actor_run: number | null
  mine: boolean
  revision?: number
  can_edit?: boolean
  last_editor?: string
  created_at: string
}

export type IssueParticipant = { name: string }
export type IssuePostEdit = { revision: number; editor: string | null; edited_at: string }
export type IssuePostEdits = { edits: IssuePostEdit[]; next_before: number | null }
export type IssuePostRevision = { body: string | null; previous_body: string | null }
/** What the signed-in person may do to an issue, as the server works it out. */
export type IssueAbilities = {
  /** The statuses they may set: another closure reason, reopening, or pointing a duplicate elsewhere. */
  statuses: IssueStatus[]
  edit: boolean
  change_visibility: boolean
  close_as_duplicate: boolean
  change_progress: boolean
  lock: boolean
  delete: boolean
  /** They may see who reported an anonymous issue. */
  see_anonymous_reporter: boolean
}
export type ThreadIssue = Issue & { can: IssueAbilities }
export type IssueThread = { issue: ThreadIssue; posts: IssuePost[]; participants: IssueParticipant[]; follower_names: string[]; anonymous_followers: number }
export type IssuePage = { issues: Issue[]; next_before: number | null }
export type IssueServer = { id: number; name: string; service_type: string }

const id = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) > 0
const count = (v: unknown, min: number, max: number): v is number => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length <= max
const filled = (v: unknown, max: number): v is string => text(v, max) && v !== ''
const stamp = (v: unknown): v is string => filled(v, 40)
const has = (map: object, v: unknown): boolean => typeof v === 'string' && Object.keys(map).includes(v)
const bool = (v: unknown): v is boolean => typeof v === 'boolean'

/** Whether the title fields are a valid title, or all empty for an issue without one. */
function validTitle(v: Issue): boolean {
  if (v.media_type === null) {
    return v.tmdb_id === null && v.album_id === null && v.artist === null && v.title === null && v.year === null && v.poster_url === null && v.season === null && v.episode === null && v.disc === null && v.track === null &&
      issueKinds(null).includes(v.kind)
  }
  const { media_type } = parseNamedTitle(v)
  return filled(v.title, 300) && issueKinds(media_type).includes(v.kind) &&
    (v.year === null || count(v.year, 1870, 2200)) && (v.poster_url === null || (text(v.poster_url, 1024) && v.poster_url.startsWith('/api/discover/images?'))) &&
    (media_type === 'album' && v.track !== null ? count(v.disc, 1, 1000) && count(v.track, 1, 10000) : v.disc === null && v.track === null) &&
    (media_type !== 'tv' ? v.season === null && v.episode === null
      : (v.season === null || count(v.season, 0, 1000)) && (v.episode === null || (v.season !== null && count(v.episode, 1, 10000))))
}

/** The title an issue is about, or null. */
export function issueTitle(issue: Pick<Issue, 'media_type' | 'tmdb_id' | 'album_id'>): TitleRef | null {
  if (issue.media_type === 'album') return issue.album_id ? { media_type: 'album', album_id: issue.album_id } : null
  return issue.media_type && issue.tmdb_id ? { media_type: issue.media_type, tmdb_id: issue.tmdb_id } : null
}

export function parseIssue(value: unknown): Issue {
  const v = value as Issue
  if (!v || !id(v.id) || !filled(v.subject, ISSUE_SUBJECT_MAX) || !has(ISSUE_KINDS, v.kind) || !has(ISSUE_VISIBILITY, v.visibility) ||
    (v.kind === 'account' && v.visibility !== 'private') || !bool(v.anonymous) || !validTitle(v) ||
    (v.server_id === null ? v.server !== null || v.service_type !== null || v.server_color !== null : !id(v.server_id) || !filled(v.server, 300) || !filled(v.service_type, 40) || (v.server_color !== null && (typeof v.server_color !== 'string' || !/^#[0-9a-f]{6}$/i.test(v.server_color)))) ||
    !has(ISSUE_STATUS, v.status) || !has(ISSUE_PROGRESS, v.progress) || (v.duplicate_of !== null && (v.status !== 'duplicate' || !id(v.duplicate_of) || v.duplicate_of === v.id)) ||
    !filled(v.reporter, 300) || !bool(v.mine) || !bool(v.can_post) || !bool(v.conversation_locked) || !count(v.followers, 0, 1_000_000) || !bool(v.following) || !bool(v.can_follow) ||
    !count(v.posts, 0, 1_000_000) || !stamp(v.last_post_at) || !id(v.revision) || !stamp(v.created_at) || !stamp(v.updated_at))
    throw Error('Invalid issue')
  return { id: v.id, subject: v.subject, kind: v.kind, visibility: v.visibility, anonymous: v.anonymous, media_type: v.media_type, tmdb_id: v.tmdb_id, album_id: v.album_id, artist: v.artist,
    title: v.title, year: v.year, poster_url: v.poster_url, season: v.season, episode: v.episode, disc: v.disc, track: v.track, server_id: v.server_id, server: v.server,
    service_type: v.service_type, server_color: v.server_color, status: v.status, progress: v.progress, duplicate_of: v.duplicate_of, reporter: v.reporter, mine: v.mine, can_post: v.can_post, conversation_locked: v.conversation_locked,
    followers: v.followers, following: v.following, can_follow: v.can_follow, posts: v.posts,
    last_post_at: v.last_post_at, revision: v.revision, ...(v.has_details_edits === true ? { has_details_edits: true } : {}), created_at: v.created_at, updated_at: v.updated_at }
}

export function parseIssuePage(value: unknown): IssuePage {
  const v = value as IssuePage
  if (!v || !Array.isArray(v.issues) || v.issues.length > 25 || (v.next_before !== null && !id(v.next_before))) throw Error('Invalid issues')
  return { issues: v.issues.map(parseIssue), next_before: v.next_before }
}

const POST_KINDS: Record<IssuePostKind, true> = { message: true, fixed: true, not_planned: true, reopened: true, duplicate: true, marked_duplicate: true, unmarked_duplicate: true, mentioned: true, progress: true }

export const ISSUE_MENTION_PATTERN = /(?<![\p{L}\p{N}_#])#[1-9][0-9]*(?![\p{L}\p{N}_#])/gu

function parseIssueReference(source: IssueReferenceSource | undefined): IssueReferenceSource {
  if (!source || !id(source.id) || !has(ISSUE_VISIBILITY, source.visibility) ||
    (source.subject !== null && !filled(source.subject, ISSUE_SUBJECT_MAX)) ||
    !has(ISSUE_STATUS, source.status) || !has(ISSUE_PROGRESS, source.progress))
    throw Error('Invalid issue reference')
  return { id: source.id, visibility: source.visibility, subject: source.subject, status: source.status, progress: source.progress }
}

const optionalText = (v: unknown, max: number) => v === null || text(v, max)

/** A role as the server sends it on a post: a name and its badge look. */
const postRole = (v: unknown) => v === null || (typeof v === 'object' && v !== null && filled((v as RoleBadgeRole).name, 100) &&
  optionalText((v as RoleBadgeRole).color, 32) && optionalText((v as RoleBadgeRole).icon, 128) && optionalText((v as RoleBadgeRole).badge_style, 32))

function parsePost(value: unknown): IssuePost {
  const p = value as IssuePost
  if (!p || !id(p.id) || !has(POST_KINDS, p.kind) || (p.body !== null && !filled(p.body, ISSUE_MESSAGE_MAX)) ||
    (p.kind === 'message' && p.body === null) || (p.kind === 'progress' && p.body !== 'open' && !has(ISSUE_PROGRESS, p.body)) || (p.duplicate_of !== null && (p.kind !== 'duplicate' || !id(p.duplicate_of))) || (p.author !== null && !text(p.author, 300)) || !bool(p.owner) || !postRole(p.role) ||
    !bool(p.reporter) || (p.actor_run !== null && !id(p.actor_run)) || !bool(p.mine) || !stamp(p.created_at) ||
    (p.duplicate_private !== undefined && (!bool(p.duplicate_private) || (p.duplicate_private && (p.duplicate_of === null || p.duplicate_subject != null)))) ||
    (p.duplicate_subject != null && (!filled(p.duplicate_subject, ISSUE_SUBJECT_MAX) || p.kind !== 'duplicate' || p.duplicate_of === null || !has(ISSUE_STATUS, p.duplicate_status) || !has(ISSUE_PROGRESS, p.duplicate_progress))) ||
    ((p.duplicate_status != null || p.duplicate_progress != null) &&
      (p.duplicate_of === null || (!p.duplicate_private && p.duplicate_subject == null) || !has(ISSUE_STATUS, p.duplicate_status) || !has(ISSUE_PROGRESS, p.duplicate_progress))))
    throw Error('Invalid issue post')
  const duplicateEvent = p.kind === 'marked_duplicate' || p.kind === 'unmarked_duplicate'
  if ((duplicateEvent || p.kind === 'mentioned') && p.body !== null) throw Error('Invalid issue reference event')
  const mentionedIssues = p.mentioned_issues
  if (mentionedIssues !== undefined && (p.kind !== 'message' || !Array.isArray(mentionedIssues) || !mentionedIssues.every(id)))
    throw Error('Invalid mentioned issues')
  if ((p.revision !== undefined && (p.kind !== 'message' || !id(p.revision))) ||
    (p.can_edit !== undefined && (p.kind !== 'message' || !id(p.revision) || !bool(p.can_edit))) ||
    (p.last_editor !== undefined && (p.kind !== 'message' || !text(p.last_editor, 300))))
    throw Error('Invalid issue post revision')
  return { id: p.id, kind: p.kind, body: p.body, duplicate_of: p.duplicate_of, duplicate_private: p.duplicate_private ?? false, duplicate_subject: p.duplicate_subject ?? null, duplicate_status: p.duplicate_status ?? null, duplicate_progress: p.duplicate_progress ?? null, author: p.author, owner: p.owner, role: p.role, reporter: p.reporter, actor_run: p.actor_run, mine: p.mine, created_at: p.created_at,
    duplicate_source: duplicateEvent ? parseIssueReference(p.duplicate_source) : undefined,
    mention_source: p.kind === 'mentioned' ? parseIssueReference(p.mention_source) : undefined,
    mentioned_issues: mentionedIssues, revision: p.revision, can_edit: p.can_edit, last_editor: p.last_editor }
}

export type IssueTimelineItem = { kind: 'post'; post: IssuePost } | { kind: 'collapsed'; posts: IssuePost[] }

/** Groups consecutive lifecycle events by the same known actor. */
export function groupIssueTimeline(posts: IssuePost[]): IssueTimelineItem[] {
  const result: IssueTimelineItem[] = []
  let run: IssuePost[] = []
  const flush = () => {
    if (run.length < 6) result.push(...run.map(post => ({ kind: 'post' as const, post })))
    else {
      result.push(...run.slice(0, 2).map(post => ({ kind: 'post' as const, post })))
      result.push({ kind: 'collapsed', posts: run.slice(2, -2) })
      result.push(...run.slice(-2).map(post => ({ kind: 'post' as const, post })))
    }
    run = []
  }
  for (const post of posts) {
    const eligible = typeof post.actor_run === 'number' && (post.kind === 'fixed' || post.kind === 'not_planned' || post.kind === 'reopened')
    if (!eligible) { flush(); result.push({ kind: 'post', post }); continue }
    if (run.length && run[0].actor_run !== post.actor_run) flush()
    run.push(post)
  }
  flush()
  return result
}

const ABILITY_FLAGS = ['edit', 'change_visibility', 'close_as_duplicate', 'change_progress', 'lock', 'delete', 'see_anonymous_reporter'] as const

function parseAbilities(value: unknown): IssueAbilities {
  const v = value as IssueAbilities
  if (!v || !Array.isArray(v.statuses) || v.statuses.length > 4 || !v.statuses.every(status => has(ISSUE_STATUS, status)) || new Set(v.statuses).size !== v.statuses.length ||
    !ABILITY_FLAGS.every(flag => bool(v[flag])))
    throw Error('Invalid issue')
  return { statuses: [...v.statuses], edit: v.edit, change_visibility: v.change_visibility, close_as_duplicate: v.close_as_duplicate, change_progress: v.change_progress,
    lock: v.lock, delete: v.delete, see_anonymous_reporter: v.see_anonymous_reporter }
}

export function parseIssueThread(value: unknown): IssueThread {
  const v = value as IssueThread
  if (!v || !Array.isArray(v.posts) || !Array.isArray(v.participants) || !v.participants.every(person => person && filled(person.name, 300)) ||
    (v.follower_names !== undefined && (!Array.isArray(v.follower_names) || !v.follower_names.every(name => filled(name, 300)))))
    throw Error('Invalid issue')
  const issue = { ...parseIssue(v.issue), can: parseAbilities(v.issue?.can) }
  const followerNames = v.follower_names ?? []
  const anonymousFollowers = v.anonymous_followers === undefined ? 0 : v.anonymous_followers
  if (!count(anonymousFollowers, 0, issue.followers - followerNames.length)) throw Error('Invalid issue followers')
  const participants = v.participants.map(({ name }) => ({ name }))
  return { issue, posts: v.posts.map(parsePost), participants, follower_names: followerNames, anonymous_followers: anonymousFollowers }
}

export function parseIssueServers(value: unknown): IssueServer[] {
  const v = value as { servers: IssueServer[] }
  if (!v || !Array.isArray(v.servers) || v.servers.length > 500) throw Error('Invalid servers')
  return v.servers.map((s) => {
    if (!s || !id(s.id) || !filled(s.name, 300) || !filled(s.service_type, 40)) throw Error('Invalid servers')
    return { id: s.id, name: s.name, service_type: s.service_type }
  })
}

/** Which part of a show or album the issue is about; null for a movie, a whole album or an issue without a title. */
export function issueWhere(issue: Pick<Issue, 'media_type' | 'season' | 'episode'> & Partial<Pick<Issue, 'disc' | 'track'>>): string | null {
  if (issue.media_type === 'album' && issue.track) return issue.disc && issue.disc > 1 ? `Disc ${issue.disc} · Track ${issue.track}` : `Track ${issue.track}`
  if (issue.media_type !== 'tv') return null
  if (issue.season === null) return 'Whole show'
  const season = issue.season === 0 ? 'Specials' : `Season ${issue.season}`
  return issue.episode === null ? season : `${season} · Episode ${issue.episode}`
}

const CHANGES: Record<Exclude<IssuePostKind, 'message'>, string> = {
  progress: 'changed the progress', fixed: 'closed this as completed', not_planned: 'closed this as not planned', reopened: 'reopened this', duplicate: 'closed this as a duplicate',
  marked_duplicate: 'marked an issue as a duplicate of this issue',
  unmarked_duplicate: 'unmarked an issue as a duplicate of this issue',
  mentioned: 'mentioned this in another issue',
}

/** The line a status change shows in the thread. */
export function postLine(post: IssuePost): string {
  if (post.kind === 'message') return post.body ?? ''
  if (post.kind === 'progress') return `${post.mine ? 'You' : post.author ?? 'Someone'} changed progress to ${post.body === 'open' ? 'Open' : (ISSUE_PROGRESS[post.body as IssueProgress] ?? 'Unknown')}`
  const line = `${post.mine ? 'You' : post.author ?? 'Someone'} ${CHANGES[post.kind]}`
  return post.duplicate_of === null ? line : `${line} of #${post.duplicate_of}`
}

/** How many others have the problem too, or null when nobody said so. */
export const meTooLine = (followers: number) => (followers === 0 ? null : followers === 1 ? '1 person has this too' : `${followers} people have this too`)

/** The issue number someone typed, with or without "#"; null if it isn't one. */
export function issueNumber(value: string): number | null {
  const digits = value.trim().replace(/^#/, '')
  if (!/^[1-9][0-9]{0,15}$/.test(digits)) return null
  const n = Number(digits)
  return Number.isSafeInteger(n) ? n : null
}

export type IssueInput = {
  subject: string
  kind: IssueKind
  message: string
  visibility: IssueVisibility
  anonymous: boolean
  server_id?: number
  media_type?: RequestMediaType
  tmdb_id?: number
  album_id?: string
  tvdb_id?: number
  season?: number
  episode?: number
  /** A track of an album: its disc and place on it, together. */
  disc?: number
  track?: number
}

/** Whether a report can be sent; returns the problem, or null. */
export function issueInputProblem(input: IssueInput): string | null {
  const subject = input.subject.trim()
  const message = input.message.trim()
  if (subject === '') return 'Give it a subject.'
  if ([...subject].length > ISSUE_SUBJECT_MAX) return 'Keep the subject to 120 characters.'
  if (input.media_type === undefined && !issueKinds(null).includes(input.kind)) return 'Choose what the issue is about.'
  if (input.media_type !== undefined && !issueKinds(input.media_type).includes(input.kind)) return 'Choose what’s wrong with the title.'
  if (message === '') return 'Describe the problem.'
  if ([...message].length > ISSUE_MESSAGE_MAX) return 'Keep it to 2,000 characters.'
  if (input.episode !== undefined && input.season === undefined) return 'Choose the season of that episode.'
  return null
}

export type IssueCounts = { open: number; active: number; closed: number; mine: number }
export type IssueFilter = {
  scope?: 'mine' | 'all'
  status?: 'open' | 'active' | 'closed'
  q?: string
  sort?: 'newest' | 'oldest'
  media_type?: RequestMediaType
  tmdb_id?: number
  album_id?: string
  before?: number
}

export const issuesPath = (filter: IssueFilter = {}) => {
  const params = new URLSearchParams()
  for (const key of ['scope', 'status', 'media_type', 'tmdb_id', 'album_id', 'before', 'q', 'sort'] as const) {
    const value = filter[key]
    if (value !== undefined) params.set(key, String(value))
  }
  const query = params.toString()
  return query ? `/api/issues?${query}` : '/api/issues'
}

export const issueCountsPath = (search: string) => search
  ? `/api/issues/counts?${new URLSearchParams({ q: search })}`
  : '/api/issues/counts'

export const issuePath = (issue: number) => `/api/issues/${issue}`

/** Edits from before issues could be about albums or tracks don't mention those. */
export type IssueDetailsSnapshot = Pick<Issue, 'subject' | 'kind' | 'title' | 'year' | 'season' | 'episode' | 'visibility' | 'media_type' | 'tmdb_id'> & Partial<Pick<Issue, 'album_id' | 'artist' | 'disc' | 'track'>>
export type IssueDetailsEdit = {
  revision: number
  editor: string | null
  edited_at: string
  first: boolean
  before: IssueDetailsSnapshot
  after: IssueDetailsSnapshot
}
export type IssueDetailsEdits = { edits: IssueDetailsEdit[]; next_before: number | null }

export async function fetchIssueDetailsEdits(path: string): Promise<IssueDetailsEdits> {
  const { data } = await requestJson<{ data: IssueDetailsEdits }>(path)
  const validSnapshot = (snapshot: IssueDetailsSnapshot) => snapshot &&
    filled(snapshot.subject, ISSUE_SUBJECT_MAX) && has(ISSUE_KINDS, snapshot.kind) && has(ISSUE_VISIBILITY, snapshot.visibility) &&
    [snapshot.title, snapshot.artist, snapshot.album_id].every(value => value === null || value === undefined || typeof value === 'string') &&
    [snapshot.year, snapshot.season, snapshot.episode, snapshot.tmdb_id, snapshot.disc ?? null, snapshot.track ?? null].every(value => value === null || Number.isSafeInteger(value)) &&
    (snapshot.media_type === null || has(TITLE_KINDS, snapshot.media_type))
  if (!data || !Array.isArray(data.edits) || data.edits.length > 20 ||
    !data.edits.every(edit => edit && id(edit.revision) && edit.revision > 1 && bool(edit.first) &&
      (edit.editor === null || text(edit.editor, 300)) && stamp(edit.edited_at) && validSnapshot(edit.before) && validSnapshot(edit.after)) ||
    (data.next_before !== null && (!id(data.next_before) || data.next_before !== data.edits[data.edits.length - 1]?.revision))) {
    throw Error('Invalid issue edit history')
  }
  return data
}

type IssueDetailsChanges = Pick<Issue, 'subject' | 'kind'> & {
  attachment?: Pick<IssueInput, 'media_type' | 'tmdb_id' | 'album_id' | 'tvdb_id'>
}

export async function editIssueDetails(issue: Pick<Issue, 'id' | 'revision'>, changes: IssueDetailsChanges): Promise<void> {
  await requestJson(issuePath(issue.id), { method: 'PATCH', retryAuthentication: false, body: JSON.stringify({ ...changes, revision: issue.revision }) })
}

/** Where to find issues like the one being reported; null when there's nothing to match yet. */
export function similarIssuesPath(subject: string, title: TitleRef | null): string | null {
  const text = subject.trim()
  if (text === '' && !title) return null
  const params = new URLSearchParams({ subject: text })
  if (title) for (const [key, value] of Object.entries(titleRef(title))) params.set(key, String(value))
  return `/api/issues/similar?${params.toString()}`
}

export function parseSimilarIssues(value: unknown): Issue[] {
  const v = value as { issues: unknown[] }
  if (!v || !Array.isArray(v.issues) || v.issues.length > 5) throw Error('Invalid issues')
  return v.issues.map(parseIssue)
}
export const ISSUE_SERVERS_PATH = '/api/issues/servers'
export const ISSUE_SUMMARY_PATH = '/api/issues/summary'

export async function fetchIssuePage(path: string): Promise<IssuePage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseIssuePage(data)
}

export async function fetchIssueCounts(path: string): Promise<IssueCounts> {
  const { data } = await requestJson<{ data: IssueCounts }>(path)
  if (!data || ![data.open, data.active, data.closed, data.mine].every(value => count(value, 0, Number.MAX_SAFE_INTEGER))) {
    throw Error('Invalid issue counts')
  }
  return { open: data.open, active: data.active, closed: data.closed, mine: data.mine }
}

export async function fetchIssueThread(path: string): Promise<IssueThread> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseIssueThread(data)
}

export async function fetchIssuePostEdits(path: string): Promise<IssuePostEdits> {
  const { data } = await requestJson<{ data: IssuePostEdits }>(path)
  if (!data || !Array.isArray(data.edits) || data.edits.length > 20 ||
    !data.edits.every(edit => edit && id(edit.revision) && edit.revision > 1 &&
      (edit.editor === null || text(edit.editor, 300)) && stamp(edit.edited_at)) ||
    (data.next_before !== null && (!id(data.next_before) || data.next_before !== data.edits[data.edits.length - 1]?.revision))) {
    throw Error('Invalid edit history')
  }
  return data
}

export async function fetchIssuePostRevision(path: string): Promise<IssuePostRevision> {
  const { data } = await requestJson<{ data: IssuePostRevision }>(path)
  if (!data || [data.body, data.previous_body].some(body => body !== null &&
    (typeof body !== 'string' || !body || [...body].length > ISSUE_MESSAGE_MAX))) {
    throw Error('Invalid message revision')
  }
  return data
}

export async function editIssuePost(issue: number, post: number, revision: number, message: string): Promise<void> {
  const trimmed = message.trim()
  if (trimmed === '' || [...trimmed].length > ISSUE_MESSAGE_MAX) throw Error('Write a message of up to 2,000 characters.')
  await requestJson(`${issuePath(issue)}/posts/${post}`, { method: 'PATCH', retryAuthentication: false, body: JSON.stringify({ message: trimmed, revision }) })
}

export async function fetchIssueServers(path: string): Promise<IssueServer[]> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseIssueServers(data)
}

export async function fetchSimilarIssues(path: string): Promise<Issue[]> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseSimilarIssues(data)
}

/** The number of open issues, for the sidebar badge of Review Issues holders. */
export async function fetchOpenIssueCount(path: string): Promise<number> {
  const { data } = await requestJson<{ data?: { open?: unknown } }>(path)
  if (!count(data?.open, 0, Number.MAX_SAFE_INTEGER)) throw Error('Invalid summary')
  return data.open
}

/** Reports an issue; returns the new issue's ID. */
export async function reportIssue(input: IssueInput): Promise<number> {
  const problem = issueInputProblem(input)
  if (problem) throw Error(problem)
  const { data } = await requestJson<{ data: { id: unknown } }>('/api/issues', { method: 'POST', retryAuthentication: false,
    body: JSON.stringify({ ...input, subject: input.subject.trim(), message: input.message.trim() }) })
  if (!id(data?.id)) throw Error('Invalid issue')
  return data.id
}

export async function replyToIssue(issue: number, message: string): Promise<void> {
  const trimmed = message.trim()
  if (trimmed === '' || [...trimmed].length > ISSUE_MESSAGE_MAX) throw Error('Write a reply of up to 2,000 characters.')
  await requestJson(`${issuePath(issue)}/posts`, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ message: trimmed }) })
}

export async function setIssueProgress(issue: Issue, progress: IssueProgress): Promise<void> {
  await requestJson(`${issuePath(issue.id)}/progress`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ progress, revision: issue.revision }) })
}

export async function setIssueStatus(issue: Issue, status: IssueStatus, progress?: IssueProgress): Promise<void> {
  await requestJson(`${issuePath(issue.id)}/status`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ status, ...(progress ? { progress } : {}), revision: issue.revision }) })
}

export type BulkIssueStatus = 'open' | 'fixed' | 'not_planned'

export async function markIssues(issues: Pick<Issue, 'id' | 'revision'>[], status: BulkIssueStatus): Promise<number> {
  const { data } = await requestJson<{ data: { changed: number } }>('/api/issues/bulk-status', {
    method: 'POST', retryAuthentication: false,
    body: JSON.stringify({ status, issues: issues.map(({ id, revision }) => ({ id, revision })) }),
  })
  if (!count(data?.changed, 0, issues.length)) throw Error('Invalid issue status response')
  return data.changed
}

export async function deleteIssue(issue: Issue): Promise<void> {
  await requestJson(issuePath(issue.id), { method: 'DELETE', retryAuthentication: false, body: JSON.stringify({ revision: issue.revision }) })
}

export async function closeAsDuplicate(issue: Issue, original: number): Promise<void> {
  await requestJson(`${issuePath(issue.id)}/status`, { method: 'PUT', retryAuthentication: false,
    body: JSON.stringify({ status: 'duplicate', duplicate_of: original, revision: issue.revision }) })
}

/** Says "me too": the person follows the issue, may reply, and hears about it. */
export async function followIssue(issue: number): Promise<void> {
  await requestJson(`${issuePath(issue)}/follow`, { method: 'POST', retryAuthentication: false })
}

export async function unfollowIssue(issue: number): Promise<void> {
  await requestJson(`${issuePath(issue)}/follow`, { method: 'DELETE', retryAuthentication: false })
}

export async function setIssueConversationLock(issue: Issue, locked: boolean): Promise<void> {
  await requestJson(`${issuePath(issue.id)}/conversation-lock`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ locked, revision: issue.revision }) })
}

export async function setIssueVisibility(issue: Issue, visibility: IssueVisibility): Promise<void> {
  await requestJson(`${issuePath(issue.id)}/visibility`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ visibility, revision: issue.revision }) })
}

/** Issue dates use compact relative time through 30 days, then the viewer's calendar. */
export function issueDate(value: string, timeZone: string | null, now = new Date()): string {
  const date = new Date(value)
  const elapsed = now.getTime() - date.getTime()
  if (Number.isNaN(elapsed)) return '—'
  if (elapsed < 1_000) return 'just now'
  if (elapsed < 60_000) return `${Math.floor(elapsed / 1_000)}s ago`
  const minutes = Math.floor(elapsed / 60_000), hours = Math.floor(elapsed / 3_600_000), days = Math.floor(elapsed / 86_400_000)
  if (minutes < 60) return `${minutes}m ago`
  if (hours < 24) return `${hours}h ago`
  if (days < 7 || days >= 28 && days <= 30) return `${days}d ago`
  if (days <= 30) return `${Math.floor(days / 7)}w ago`
  const zone = timeZone ?? undefined
  const year = (d: Date) => new Intl.DateTimeFormat('en-US', { year: 'numeric', timeZone: zone }).format(d)
  const sameYear = year(date) === year(now)
  return `on ${new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', ...(sameYear ? {} : { year: 'numeric' }), timeZone: zone }).format(date)}`
}
