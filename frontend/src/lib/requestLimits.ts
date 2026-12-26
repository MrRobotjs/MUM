import { requestJson } from '../util/apiClient'

/** How many movies, seasons and albums someone may request in a number of days; a null limit is no limit. */
export type RequestLimits = {
  movie_limit: number | null
  movie_days: number
  season_limit: number | null
  season_days: number
  album_limit: number | null
  album_days: number
}

export type DefaultLimits = RequestLimits & { revision: number }

/** A person's limits on their user page: their own (custom), their plan's or the default, and what they've used. */
export type UserLimits = {
  custom: boolean
  /** 0 while they have no limits of their own. */
  revision: number
  limits: RequestLimits | null
  /** The plan they are on, whose limits apply while they have none of their own. */
  plan: { name: string; limits: RequestLimits } | null
  defaults: RequestLimits
  /** Administrators have no limits. */
  exempt: boolean
  used: { movies: number; seasons: number; albums: number }
}

export type Allowance = { limit: number; days: number; used: number }

/** What the signed-in person may still request; null for no limit. */
export type RequestAllowance = { exempt: boolean; movies: Allowance | null; seasons: Allowance | null; albums: Allowance | null }

const whole = (v: unknown, min: number, max: number): v is number => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const limitOk = (v: unknown) => v === null || whole(v, 1, 1000)

function validLimits(l: RequestLimits) {
  return Boolean(l) && limitsProblem(l) === null
}

const copy = (l: RequestLimits): RequestLimits => ({ movie_limit: l.movie_limit, movie_days: l.movie_days, season_limit: l.season_limit, season_days: l.season_days,
  album_limit: l.album_limit, album_days: l.album_days })

function parseLimits(value: unknown): RequestLimits {
  const l = value as RequestLimits
  if (!validLimits(l)) throw Error('Invalid request limits')
  return copy(l)
}

export function parseDefaultLimits(value: unknown): DefaultLimits {
  const v = value as DefaultLimits
  if (!v || !whole(v.revision, 1, Number.MAX_SAFE_INTEGER)) throw Error('Invalid request limits')
  return { ...parseLimits(v), revision: v.revision }
}

export function parseUserLimits(value: unknown): UserLimits {
  const v = value as UserLimits
  if (!v || typeof v.custom !== 'boolean' || !whole(v.revision, 0, Number.MAX_SAFE_INTEGER) || typeof v.exempt !== 'boolean' ||
    (v.custom ? v.limits === null : v.limits !== null) || !v.used || !whole(v.used.movies, 0, 1_000_000) || !whole(v.used.seasons, 0, 1_000_000) || !whole(v.used.albums, 0, 1_000_000))
    throw Error('Invalid request limits')
  if (v.plan !== null && (!v.plan || typeof v.plan.name !== 'string')) throw Error('Invalid request limits')
  return { custom: v.custom, revision: v.revision, limits: v.limits === null ? null : parseLimits(v.limits), plan: v.plan && { name: v.plan.name, limits: parseLimits(v.plan.limits) }, defaults: parseLimits(v.defaults), exempt: v.exempt,
    used: { movies: v.used.movies, seasons: v.used.seasons, albums: v.used.albums } }
}

function parseAllowanceOf(value: unknown): Allowance | null {
  if (value === null) return null
  const a = value as Allowance
  if (!a || !whole(a.limit, 1, 1000) || !whole(a.days, 1, 365) || !whole(a.used, 0, 1_000_000)) throw Error('Invalid allowance')
  return { limit: a.limit, days: a.days, used: a.used }
}

export function parseAllowance(value: unknown): RequestAllowance {
  const v = value as RequestAllowance
  if (!v || typeof v.exempt !== 'boolean') throw Error('Invalid allowance')
  return { exempt: v.exempt, movies: parseAllowanceOf(v.movies), seasons: parseAllowanceOf(v.seasons), albums: parseAllowanceOf(v.albums) }
}

/** The limits that apply without limits of their own, and where they come from. */
export const inheritedLimits = (u: UserLimits) => (u.plan ? { from: `Plan ${u.plan.name}`, limits: u.plan.limits } : { from: 'Default', limits: u.defaults })

/** Whether the limits can be saved; returns the problem, or null. */
export function limitsProblem(l: RequestLimits): string | null {
  if (![l.movie_limit, l.season_limit, l.album_limit].every(limitOk)) return 'A limit is 1 to 1,000 requests.'
  if (![l.movie_days, l.season_days, l.album_days].every((days) => whole(days, 1, 365))) return 'A period is 1 to 365 days.'
  return null
}

export const sameLimits = (a: RequestLimits, b: RequestLimits) => JSON.stringify(copy(a)) === JSON.stringify(copy(b))

const count = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
const every = (days: number) => (days === 1 ? 'a day' : days === 7 ? 'every 7 days' : `every ${days} days`)
const period = (days: number) => (days === 1 ? 'today' : days === 7 ? 'this week' : `in ${days} days`)

/** One line naming the limits, for a card's summary. */
export function describeLimits(l: RequestLimits) {
  if (l.movie_limit === null && l.season_limit === null && l.album_limit === null) return 'No limits'
  const part = (limit: number | null, days: number, word: string) => (limit === null ? `no limit on ${word}s` : `${count(limit, word)} ${every(days)}`)
  const text = [part(l.movie_limit, l.movie_days, 'movie'), part(l.season_limit, l.season_days, 'season'), part(l.album_limit, l.album_days, 'album')].join(' · ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/** What the signed-in person may still request of one type, or null when no limit applies. */
export function allowanceFor(a: RequestAllowance | undefined, kind: 'movie' | 'season' | 'album'): { text: string; left: number } | null {
  const x = a && !a.exempt ? a[`${kind}s`] : null
  if (!x) return null
  const left = Math.max(x.limit - x.used, 0)
  return { left, text: left === 0 ? `No ${kind} requests left; ${x.limit} ${every(x.days)}` : `${left} of ${x.limit} ${kind} request${x.limit === 1 ? '' : 's'} left ${period(x.days)}` }
}

/** Lines saying what the signed-in person may still request. */
export function describeAllowance(a: RequestAllowance): string[] {
  return (['movie', 'season', 'album'] as const).flatMap((kind) => allowanceFor(a, kind)?.text ?? [])
}

export const DEFAULT_LIMITS_PATH = '/api/settings/request-limits'
export const ALLOWANCE_PATH = '/api/requests/allowance'
export const userLimitsPath = (user: string) => `/api/users/${encodeURIComponent(user)}/request-limits`

export async function fetchDefaultLimits(): Promise<DefaultLimits> {
  const { data } = await requestJson<{ data: unknown }>(DEFAULT_LIMITS_PATH)
  return parseDefaultLimits(data)
}

export async function saveDefaultLimits(values: RequestLimits, revision: number): Promise<void> {
  const problem = limitsProblem(values)
  if (problem) throw Error(problem)
  await requestJson(DEFAULT_LIMITS_PATH, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision, ...copy(values) }) })
}

export async function fetchUserLimits(user: string): Promise<UserLimits> {
  const { data } = await requestJson<{ data: unknown }>(userLimitsPath(user))
  return parseUserLimits(data)
}

/** Saves a person's own limits, or with custom false puts them back on their plan's or the default. */
export async function saveUserLimits(user: string, revision: number, custom: boolean, values: RequestLimits): Promise<void> {
  const problem = custom ? limitsProblem(values) : null
  if (problem) throw Error(problem)
  await requestJson(userLimitsPath(user), { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision, custom, ...copy(values) }) })
}

export async function fetchAllowance(): Promise<RequestAllowance> {
  const { data } = await requestJson<{ data: unknown }>(ALLOWANCE_PATH)
  return parseAllowance(data)
}
