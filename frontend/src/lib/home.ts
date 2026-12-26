import type { ActiveSession } from '../types/streaming'
import { requestJson } from '../util/apiClient'
import { displayCalendarDayDifference } from './accountDisplay'
import { observationPosition, observationProgress } from './activityHistory'
import type { LiveStreamsData } from './liveStreams'
import { webAddress, type OwnMembership } from './ownSubscription'

/** A server of the signed-in person's: one they can open, are invited to, or whose access is turned off. */
export type HomeServer = {
  server_id: number
  server_name: string
  service_type: string
  server_color: string
  username: string
  state: 'ready' | 'invited' | 'turned_off'
  url: string | null
  access_ends_at: string | null
}

export type HomePlay = {
  id: string
  server_id: number
  server_name: string
  service_type: string
  media_type: string
  title: string
  parent_title: string | null
  played_at: string
  poster_url: string | null
}

/** A new title in a library the person can open. */
export type HomeTitle = {
  id: number
  server_id: number
  server_name: string
  service_type: string
  library_name: string
  item_type: string
  title: string
  year: number | null
  added_at: string
  poster_url: string | null
}

/** What administrators tell everyone. The title can be empty. */
export type HomeMessage = { title: string; text: string }

export type Home = { message: HomeMessage | null; access_ends_at: string | null; servers: HomeServer[]; recent_plays: HomePlay[]; recently_added: HomeTitle[] }

/** One of their streams, with only what its own viewer sees. */
export type HomeStream = {
  id: string
  server_id: number
  server_name: string
  service_type: string
  server_color: string
  media_type: string
  title: string
  parent_title: string
  grandparent_title: string
  year: string
  paused: boolean
  position_ticks: string | null
  duration_ticks: string | null
  last_observed_at: string
  quality: string
  transcoding: boolean
  device: string
  poster_url: string | null
}

export const HOME_API_PATH = '/api/account/home'
export const WATCHING_PATH = '/api/account/watching'

const id = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 1
const text = (v: unknown): v is string => typeof v === 'string' && v !== ''
const time = (v: unknown): v is string => text(v) && Number.isFinite(Date.parse(v))
const orNull = <T>(v: unknown, is: (v: unknown) => v is T): v is T | null => v === null || is(v)
const ticks = (v: unknown): v is string => typeof v === 'string' && /^\d{1,19}$/.test(v)
const picture = (v: unknown): v is string => typeof v === 'string' && /^\/api\/(activity|media)\/[a-z-]+\/\d+\?/.test(v)
const onServer = (v: { server_id: unknown; server_name: unknown; service_type: unknown }) => id(v.server_id) && typeof v.server_name === 'string' && text(v.service_type)

function parseServer(value: unknown): HomeServer {
  const s = value as HomeServer
  if (!s || !onServer(s) || typeof s.server_color !== 'string' || typeof s.username !== 'string' || !['ready', 'invited', 'turned_off'].includes(s.state) || !orNull(s.url, text) || !orNull(s.access_ends_at, time)) throw Error('Invalid server')
  return { server_id: s.server_id, server_name: s.server_name, service_type: s.service_type, server_color: s.server_color, username: s.username, state: s.state, url: webAddress(s.url), access_ends_at: s.access_ends_at }
}

function parsePlay(value: unknown): HomePlay {
  const p = value as HomePlay
  if (!p || !onServer(p) || !text(p.id) || typeof p.media_type !== 'string' || typeof p.title !== 'string' || !orNull(p.parent_title, (v): v is string => typeof v === 'string') || !time(p.played_at) || !orNull(p.poster_url, picture)) throw Error('Invalid play')
  return { id: p.id, server_id: p.server_id, server_name: p.server_name, service_type: p.service_type, media_type: p.media_type, title: p.title, parent_title: p.parent_title, played_at: p.played_at, poster_url: p.poster_url }
}

function parseTitle(value: unknown): HomeTitle {
  const t = value as HomeTitle
  if (!t || !onServer(t) || !id(t.id) || typeof t.library_name !== 'string' || typeof t.item_type !== 'string' || !text(t.title) || !orNull(t.year, (v): v is number => Number.isSafeInteger(v)) || !time(t.added_at) || !orNull(t.poster_url, picture)) throw Error('Invalid title')
  return { id: t.id, server_id: t.server_id, server_name: t.server_name, service_type: t.service_type, library_name: t.library_name, item_type: t.item_type, title: t.title, year: t.year, added_at: t.added_at, poster_url: t.poster_url }
}

export const HOME_MESSAGE_PATH = '/api/settings/home-message'
export const HOME_MESSAGE_TITLE_MAX = 100
export const HOME_MESSAGE_TEXT_MAX = 1000

function parseMessage(value: unknown): HomeMessage | null {
  if (value === null) return null
  const m = value as HomeMessage
  if (!m || typeof m.title !== 'string' || !text(m.text)) throw Error('Invalid message')
  return { title: m.title, text: m.text }
}

/** Shows a message on everyone's Home page; an empty text removes it. */
export const saveHomeMessage = async (message: HomeMessage) =>
  parseMessage((await requestJson<{ data: { message: unknown } }>(HOME_MESSAGE_PATH, { method: 'PUT', body: JSON.stringify(message) })).data.message)

/** A message in pieces: plain text, and the web addresses in it with where they lead. */
export function messageParts(value: string): { text: string; url: string | null }[] {
  return value.split(/(https?:\/\/[^\s<>"]*[^\s<>".,;:!?'”’)\]])/i).map((part, i) => ({ text: part, url: i % 2 ? webAddress(part) : null })).filter((part) => part.text)
}

export function parseHome(value: unknown): Home {
  const h = value as Home
  if (!h || !orNull(h.access_ends_at, time) || !Array.isArray(h.servers) || !Array.isArray(h.recent_plays) || !Array.isArray(h.recently_added)) throw Error('Invalid Home page')
  return { message: parseMessage(h.message), access_ends_at: h.access_ends_at, servers: h.servers.map(parseServer), recent_plays: h.recent_plays.map(parsePlay), recently_added: h.recently_added.map(parseTitle) }
}

export const fetchHome = async () => parseHome((await requestJson<{ data: unknown }>(HOME_API_PATH)).data)

function parseStream(value: unknown): HomeStream {
  const s = value as HomeStream
  if (!s || !onServer(s) || !text(s.id) || [s.server_color, s.media_type, s.title, s.parent_title, s.grandparent_title, s.year, s.quality, s.device].some((v) => typeof v !== 'string') ||
    typeof s.paused !== 'boolean' || typeof s.transcoding !== 'boolean' || !orNull(s.position_ticks, ticks) || !orNull(s.duration_ticks, ticks) || !time(s.last_observed_at) || !orNull(s.poster_url, picture)) throw Error('Invalid stream')
  return s
}

/** "Original (6.9 Mbps)", or that the server converts it for the device. */
const qualityText = (s: HomeStream) => [s.quality, s.transcoding ? 'Converted for this device' : ''].filter(Boolean).join(' · ')

const seconds = (value: string | null) => (value === null ? undefined : Number(BigInt(value) / 10000000n))

function streamSession(s: HomeStream, readAt: string): ActiveSession {
  return {
    session_key: `${s.server_id}:${s.id}`, user: '', library_name: '', stream_detail: '', location_detail: '',
    media_title: s.title, grandparent_title: s.grandparent_title, parent_title: s.parent_title, media_type: s.media_type, year: s.year, thumb_url: s.poster_url ?? undefined,
    service_type: s.service_type, server_name: s.server_name, player_title: s.device, quality_detail: qualityText(s), state: s.paused ? 'paused' : 'playing',
    progress: observationProgress(s.position_ticks, s.duration_ticks) ?? 0, current_time: observationPosition(s.position_ticks), duration: observationPosition(s.duration_ticks),
    position_seconds: seconds(s.position_ticks), duration_seconds: seconds(s.duration_ticks), observed_age_ms: Math.max(0, Date.parse(readAt) - Date.parse(s.last_observed_at)),
  }
}

/** Their streams the way the playback clock takes them, with each server's colour. */
export type Watching = { live: LiveStreamsData; colors: Record<string, string> }

export function parseWatching(value: unknown, receivedAt: number): Watching {
  const w = value as { read_at: string; streams: unknown[] }
  if (!w || !time(w.read_at) || !Array.isArray(w.streams)) throw Error('Invalid streams')
  const streams = w.streams.map(parseStream)
  return {
    live: { sessions: streams.map((s) => streamSession(s, w.read_at)), total_count: streams.length, read_at: w.read_at, received_at: receivedAt, unavailable_sources: [] },
    colors: Object.fromEntries(streams.map((s) => [`${s.server_id}:${s.id}`, s.server_color])),
  }
}

export const fetchWatching = async () => parseWatching((await requestJson<{ data: unknown }>(WATCHING_PATH)).data, Date.now())

/** What a play is listed as: the show it belongs to, with the episode under it. Audiobookshelf gives the author there, so its books keep their own title. */
export function playTitle(play: Pick<HomePlay, 'service_type' | 'title' | 'parent_title'>): { title: string; episode: string | null } {
  if (!play.parent_title || play.service_type === 'audiobookshelf') return { title: play.title || 'Unknown Title', episode: null }
  return { title: play.parent_title, episode: play.title || null }
}

/** Access that ends within this many days is worth a notice. */
export const ENDING_SOON_DAYS = 7

export type HomeNotice =
  | { kind: 'invited'; server: HomeServer }
  | { kind: 'unpaid'; member: OwnMembership }
  /** What ends is a free trial, a plan, a server, or all of their access. */
  | { kind: 'ending'; what: 'trial' | 'plan' | 'server' | 'access'; name: string; at: string; days: number }

/** What needs someone's attention, most pressing first. now is when it is read, in their time zone. */
export function homeNotices(home: Home, member: OwnMembership | null, now: string, display: Parameters<typeof displayCalendarDayDifference>[2]): HomeNotice[] {
  const notices: HomeNotice[] = home.servers.filter((s) => s.state === 'invited').map((server) => ({ kind: 'invited', server }))
  const ending = (what: 'trial' | 'plan' | 'server' | 'access', name: string, at: string | null) => {
    const days = at && Date.parse(at) > Date.parse(now) ? displayCalendarDayDifference(at, now, display) : null
    if (at && days !== null && days <= ENDING_SOON_DAYS) notices.push({ kind: 'ending', what, name, at, days })
  }
  if (member?.status === 'payment_due') notices.push({ kind: 'unpaid', member })
  if (member && member.status !== 'ended') {
    // A plan that renews, or that moves on to a free one, doesn't end their access.
    if ((member.status === 'active' || member.status === 'trial') && !(member.by_stripe && member.cancels_at === null) && !member.next_plan_name) ending(member.status === 'trial' ? 'trial' : 'plan', member.plan.values.name, member.access_ends_at)
    return notices
  }
  ending('access', '', home.access_ends_at)
  for (const s of home.servers) if (s.state === 'ready' && s.access_ends_at !== home.access_ends_at) ending('server', s.server_name, s.access_ends_at)
  return notices
}

const inDays = (days: number) => (days === 0 ? 'today' : days === 1 ? 'tomorrow' : `in ${days} days`)

/** The title and line of a notice about access that ends on date. */
export function endingText(notice: Extract<HomeNotice, { kind: 'ending' }>, date: string): { title: string; text: string } {
  const what = { trial: `Your free trial of ${notice.name} ends`, plan: `Your ${notice.name} plan ends`, server: `Your access to ${notice.name} ends`, access: 'Your access ends' }[notice.what]
  return { title: `${what} ${inDays(notice.days)}`, text: `It ends on ${date}. ${notice.what === 'trial' || notice.what === 'plan' ? 'See your subscription for how to keep it.' : 'Ask your administrator if you want to stay longer.'}` }
}
