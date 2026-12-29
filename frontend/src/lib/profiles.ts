import { ApiError, requestJson } from '../util/apiClient'
import { parseNamedTitle, type NamedTitle } from './requests'
import { parseDownloadStage, type DownloadStage, type RequestStatus } from './requestStage'

/** Who can see a profile: only its person, or everyone who is signed in. */
export type ProfileVisibility = 'me' | 'everyone'

/** The parts of a profile, in the order the page shows them. */
export const PROFILE_SECTIONS = ['watching_now', 'recently_watched', 'most_watched', 'requests', 'joined'] as const
export type ProfileSection = typeof PROFILE_SECTIONS[number]
export type ProfileSections = Record<ProfileSection, boolean>

export type ProfileLibrary = { id: number; name: string; server_name: string; service_type: string; private: boolean }

export type ProfileSettings = {
  revision: number
  name: string
  about: string
  visible_to: ProfileVisibility
  sections: ProfileSections
  libraries: ProfileLibrary[]
}

type Titled = { media_type: string; title: string; private: boolean; poster_url: string | null }
export type ProfileStream = Titled & { parent_title: string; grandparent_title: string; paused: boolean; percent: number | null }
export type ProfilePlay = Titled & { subtitle: string | null; days_ago: number }
export type ProfileMostWatched = Titled & { count: number; counted: 'episodes' | 'plays' }
export type ProfileRequest = NamedTitle & {
  title: string
  year: number | null
  seasons: number[]
  status: RequestStatus
  download_stage: DownloadStage | null
  days_ago: number
  poster_url: string | null
}

/** A profile. A part is null when the person doesn't share it. */
export type Profile = Partial<import('./avatarCharacters').AvatarChoice> & {
  user_uuid: string
  mine: boolean
  name: string
  about: string
  joined: string | null
  /** Who sees which part, only on your own profile. */
  sharing: { visible_to: ProfileVisibility; sections: ProfileSections } | null
  watching_now: ProfileStream[] | null
  recently_watched: ProfilePlay[] | null
  most_watched: ProfileMostWatched[] | null
  requests: ProfileRequest[] | null
}

export const PROFILE_NAME_MAX = 40
export const PROFILE_ABOUT_MAX = 200
export const PROFILE_SETTINGS_PATH = '/api/account/profile-settings'
export const PROFILES_SETTING_PATH = '/api/settings/profiles'
export const profilePath = (user: string, asOthers = false) => `/api/profiles/${encodeURIComponent(user)}${asOthers ? '?as=others' : ''}`

const text = (v: unknown): v is string => typeof v === 'string'
const count = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0
const orNull = <T>(v: unknown, is: (v: unknown) => v is T): v is T | null => v === null || is(v)
const picture = (v: unknown): v is string => text(v) && /^\/api\/(activity|media|profiles|discover)\/[\w/-]+\?/.test(v)
const visibility = (v: unknown): v is ProfileVisibility => v === 'me' || v === 'everyone'

function parseSections(value: unknown): ProfileSections {
  const s = value as ProfileSections
  if (!s || PROFILE_SECTIONS.some((part) => typeof s[part] !== 'boolean')) throw Error('Invalid profile')
  return { watching_now: s.watching_now, recently_watched: s.recently_watched, most_watched: s.most_watched, requests: s.requests, joined: s.joined }
}

export function parseProfileSettings(value: unknown): ProfileSettings {
  const s = value as ProfileSettings
  if (!s || !count(s.revision) || !text(s.name) || !text(s.about) || !visibility(s.visible_to) || !Array.isArray(s.libraries)) throw Error('Invalid profile settings')
  return {
    revision: s.revision, name: s.name, about: s.about, visible_to: s.visible_to, sections: parseSections(s.sections),
    libraries: s.libraries.map((l) => {
      if (!l || !count(l.id) || !text(l.name) || !text(l.server_name) || !text(l.service_type) || typeof l.private !== 'boolean') throw Error('Invalid library')
      return { id: l.id, name: l.name, server_name: l.server_name, service_type: l.service_type, private: l.private }
    }),
  }
}

function parseTitled(t: Titled): Titled {
  if (!t || !text(t.media_type) || !text(t.title) || typeof t.private !== 'boolean' || !orNull(t.poster_url, picture)) throw Error('Invalid title')
  return { media_type: t.media_type, title: t.title, private: t.private, poster_url: t.poster_url }
}

function parseStream(s: ProfileStream): ProfileStream {
  const titled = parseTitled(s)
  if (!text(s.parent_title) || !text(s.grandparent_title) || typeof s.paused !== 'boolean' || !orNull(s.percent, count)) throw Error('Invalid stream')
  return { ...titled, parent_title: s.parent_title, grandparent_title: s.grandparent_title, paused: s.paused, percent: s.percent }
}

function parsePlay(p: ProfilePlay): ProfilePlay {
  const titled = parseTitled(p)
  if (!orNull(p.subtitle, text) || !count(p.days_ago)) throw Error('Invalid play')
  return { ...titled, subtitle: p.subtitle, days_ago: p.days_ago }
}

function parseMostWatched(m: ProfileMostWatched): ProfileMostWatched {
  const titled = parseTitled(m)
  if (!count(m.count) || (m.counted !== 'episodes' && m.counted !== 'plays')) throw Error('Invalid title')
  return { ...titled, count: m.count, counted: m.counted }
}

const STATUSES: readonly RequestStatus[] = ['pending', 'approved', 'processing', 'completed']

function parseRequest(r: ProfileRequest): ProfileRequest {
  if (!r || !text(r.title) || !orNull(r.year, count) || !Array.isArray(r.seasons) || !r.seasons.every(count) || !STATUSES.includes(r.status) || !count(r.days_ago) || !orNull(r.poster_url, picture)) throw Error('Invalid request')
  return { ...parseNamedTitle(r), title: r.title, year: r.year, seasons: [...r.seasons], status: r.status, download_stage: parseDownloadStage(r.download_stage), days_ago: r.days_ago, poster_url: r.poster_url }
}

function parseList<T>(value: T[] | null, parse: (item: T) => T): T[] | null {
  if (value === null) return null
  if (!Array.isArray(value)) throw Error('Invalid profile')
  return value.map(parse)
}

export function parseProfile(value: unknown): Profile {
  const p = value as Profile
  if (!p || !text(p.user_uuid) || typeof p.mine !== 'boolean' || !text(p.name) || !text(p.about) || !orNull(p.joined, (v): v is string => text(v) && /^\d{4}-(0[1-9]|1[0-2])$/.test(v)) ||
    (p.sharing !== null && !visibility(p.sharing?.visible_to))) throw Error('Invalid profile')
  return {
    avatar_character: p.avatar_character, avatar_color: p.avatar_color,
    user_uuid: p.user_uuid, mine: p.mine, name: p.name, about: p.about, joined: p.joined,
    sharing: p.sharing && { visible_to: p.sharing.visible_to, sections: parseSections(p.sharing.sections) },
    watching_now: parseList(p.watching_now, parseStream), recently_watched: parseList(p.recently_watched, parsePlay),
    most_watched: parseList(p.most_watched, parseMostWatched), requests: parseList(p.requests, parseRequest),
  }
}

export const fetchProfile = async (path: string) => parseProfile((await requestJson<{ data: unknown }>(path)).data)
export const fetchProfileSettings = async () => parseProfileSettings((await requestJson<{ data: unknown }>(PROFILE_SETTINGS_PATH)).data)

/** Saves everything the person chose. The revision says which settings they were looking at. */
export const saveProfileSettings = async ({ revision, name, about, visible_to, sections, libraries }: ProfileSettings) =>
  parseProfileSettings((await requestJson<{ data: unknown }>(PROFILE_SETTINGS_PATH, {
    method: 'PUT',
    body: JSON.stringify({ revision, name, about, visible_to, sections, private_libraries: libraries.filter((l) => l.private).map((l) => l.id) }),
  })).data)

function parseEnabled(value: { data: { enabled: unknown } }) {
  if (typeof value.data?.enabled !== 'boolean') throw Error('Invalid setting')
  return value.data.enabled
}
/** Whether this MUM has profiles, for the administrators' setting. */
export const fetchProfilesSetting = async () => parseEnabled(await requestJson<{ data: { enabled: unknown } }>(PROFILES_SETTING_PATH))
export const saveProfilesSetting = async (enabled: boolean) => parseEnabled(await requestJson<{ data: { enabled: unknown } }>(PROFILES_SETTING_PATH, { method: 'PUT', body: JSON.stringify({ enabled }) }))

/** A private profile and one that doesn't exist look the same. */
export const profileUnavailable = (error: unknown) => error instanceof ApiError && error.status === 404

/** "Today", "3 days ago" or "2 weeks ago": never closer than a day. */
export function daysAgoText(days: number) {
  if (days <= 0) return 'Today'
  if (days === 1) return 'Yesterday'
  if (days < 7) return `${days} days ago`
  if (days < 14) return 'Last week'
  if (days < 60) return `${Math.floor(days / 7)} weeks ago`
  if (days < 365) return `${Math.floor(days / 30)} months ago`
  return 'Over a year ago'
}

/** "31 episodes", "Watched twice" or "Played 4 times". */
export function describeMostWatched({ count: times, counted, media_type }: Pick<ProfileMostWatched, 'count' | 'counted' | 'media_type'>) {
  if (counted === 'episodes') return times === 1 ? '1 episode' : `${times} episodes`
  const verb = ['movie', 'video', 'clip'].includes(media_type.toLowerCase()) ? 'Watched' : 'Played'
  return `${verb} ${times === 1 ? 'once' : times === 2 ? 'twice' : `${times} times`}`
}

/** "March 2025" from "2025-03". */
export const joinedText = (month: string) => new Date(`${month}-01T00:00:00Z`).toLocaleDateString('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' })
