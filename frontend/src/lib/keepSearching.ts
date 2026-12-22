import { requestJson } from '../util/apiClient'
import type { ArrKind } from './arrServers'
import { parseOffsetTimestamp } from '../util/calendarDates'

/** How Sonarr searches for missing episodes. Radarr always searches per movie. */
export const SEARCH_BY = [
  { value: 'season', label: 'A whole season' },
  { value: 'show', label: 'The whole show' },
  { value: 'episode', label: 'Single episodes' },
] as const

export type KeepSearchingSettings = {
  enabled: boolean
  missing_per_run: number
  upgrades_per_run: number
  interval_minutes: number
  hourly_cap: number
  monitored_only: boolean
  skip_unreleased: boolean
  release_delay_days: number
  forget_hours: number
  queue_limit: number | null
  skip_tags: number[]
  search_by: string
  schedule: SearchScheduleRule[]
}

export type SearchScheduleRule = { minute: number; action: 'enable' | 'disable' | 'limit'; limit: number }

export type KeepSearchingRun = {
  started_at: string
  finished_at: string
  missing_searched: number
  upgrades_searched: number
  code: 'searched' | 'nothing_to_search' | 'cap_reached' | 'queue_full' | 'failed' | 'stopped'
  message: string
  titles: string[]
}

export type KeepSearchingState = 'off' | 'running' | 'paused' | 'scheduled'

export type KeepSearching = KeepSearchingSettings & {
  server_id: number
  /** 0 until the settings are first saved; the values are then the defaults. */
  revision: number
  state: KeepSearchingState
  next_run_at: string | null
  last_finished_at: string | null
  searches_24h: number
  runs: KeepSearchingRun[]
}

/** The limits the server accepts for each number. */
export const KEEP_SEARCHING_LIMITS = {
  missing_per_run: [0, 50],
  upgrades_per_run: [0, 50],
  interval_minutes: [1, 10080],
  hourly_cap: [1, 200],
  release_delay_days: [0, 365],
  forget_hours: [1, 2160],
  queue_limit: [0, 10000],
} as const

const RUN_CODES = ['searched', 'nothing_to_search', 'cap_reached', 'queue_full', 'failed', 'stopped']
const STATES = ['off', 'running', 'paused', 'scheduled']

const whole = (v: unknown, [min, max]: readonly [number, number]) => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const stamp = (v: unknown) => typeof v === 'string' && v.length <= 64 && parseOffsetTimestamp(v) !== null
const L = KEEP_SEARCHING_LIMITS

function validSettings(s: KeepSearchingSettings) {
  return typeof s.enabled === 'boolean' && typeof s.monitored_only === 'boolean' && typeof s.skip_unreleased === 'boolean' &&
    whole(s.missing_per_run, L.missing_per_run) && whole(s.upgrades_per_run, L.upgrades_per_run) && whole(s.interval_minutes, L.interval_minutes) &&
    whole(s.hourly_cap, L.hourly_cap) && whole(s.release_delay_days, L.release_delay_days) && whole(s.forget_hours, L.forget_hours) &&
    (s.queue_limit === null || whole(s.queue_limit, L.queue_limit)) &&
    Array.isArray(s.skip_tags) && s.skip_tags.length <= 20 && s.skip_tags.every((t) => Number.isSafeInteger(t) && t > 0) && new Set(s.skip_tags).size === s.skip_tags.length &&
    SEARCH_BY.some((o) => o.value === s.search_by) && Array.isArray(s.schedule) && s.schedule.length <= 24 &&
    s.schedule.every((r, i) => whole(r.minute, [0, 1439]) && ['enable', 'disable', 'limit'].includes(r.action) && (r.action === 'limit' ? whole(r.limit, [1, 200]) : r.limit === 0) &&
      !s.schedule.slice(0, i).some(p => p.minute === r.minute && (p.action === 'limit') === (r.action === 'limit')))
}

const settingsOf = (s: KeepSearchingSettings): KeepSearchingSettings => ({
  enabled: s.enabled, missing_per_run: s.missing_per_run, upgrades_per_run: s.upgrades_per_run, interval_minutes: s.interval_minutes, hourly_cap: s.hourly_cap,
  monitored_only: s.monitored_only, skip_unreleased: s.skip_unreleased, release_delay_days: s.release_delay_days, forget_hours: s.forget_hours,
  queue_limit: s.queue_limit, skip_tags: [...s.skip_tags], search_by: s.search_by, schedule: s.schedule.map(r => ({ ...r })),
})

function parseRun(value: unknown): KeepSearchingRun {
  const r = value as KeepSearchingRun
  if (!r || !stamp(r.started_at) || !stamp(r.finished_at) || !whole(r.missing_searched, [0, 50]) || !whole(r.upgrades_searched, [0, 50]) ||
    !RUN_CODES.includes(r.code) || typeof r.message !== 'string' || r.message.length > 200 ||
    !Array.isArray(r.titles) || r.titles.length > 100 || !r.titles.every((t) => typeof t === 'string' && t.length <= 300))
    throw Error('Invalid Keep searching run')
  return { started_at: r.started_at, finished_at: r.finished_at, missing_searched: r.missing_searched, upgrades_searched: r.upgrades_searched, code: r.code, message: r.message, titles: [...r.titles] }
}

export function parseKeepSearching(value: unknown): KeepSearching {
  const v = value as KeepSearching
  if (!v || !Number.isSafeInteger(v.server_id) || v.server_id < 1 || !Number.isSafeInteger(v.revision) || v.revision < 0 || !validSettings(v) ||
    !STATES.includes(v.state) || (v.next_run_at !== null && !stamp(v.next_run_at)) || (v.last_finished_at !== null && !stamp(v.last_finished_at)) ||
    !Number.isSafeInteger(v.searches_24h) || v.searches_24h < 0 || !Array.isArray(v.runs) || v.runs.length > 10)
    throw Error('Invalid Keep searching settings')
  return { ...settingsOf(v), server_id: v.server_id, revision: v.revision, state: v.state, next_run_at: v.next_run_at, last_finished_at: v.last_finished_at,
    searches_24h: v.searches_24h, runs: v.runs.map(parseRun) }
}

export function parseKeepSearchingList(value: unknown): KeepSearching[] {
  const servers = (value as { servers?: unknown })?.servers
  if (!Array.isArray(servers) || servers.length > 1001) throw Error('Invalid Keep searching list')
  const parsed = servers.map(parseKeepSearching)
  if (new Set(parsed.map((s) => s.server_id)).size !== parsed.length) throw Error('Repeated Keep searching server')
  return parsed
}

export const keepSearchingValues = (view: KeepSearching): KeepSearchingSettings => settingsOf(view)

/** Whether the values can be saved for this kind of server; returns the first problem, or null. */
export function keepSearchingProblem(kind: ArrKind, s: KeepSearchingSettings): string | null {
  if (!validSettings(s)) return 'Check the numbers: one is outside what’s allowed.'
  if (kind === 'radarr' && s.search_by !== 'season') return 'Radarr searches one movie at a time.'
  if (s.enabled && s.missing_per_run === 0 && s.upgrades_per_run === 0) return 'Search for at least one missing title or upgrade per run.'
  return null
}

const sameSettings = (a: KeepSearchingSettings, b: KeepSearchingSettings) => JSON.stringify(settingsOf(a)) === JSON.stringify(settingsOf(b))
export const keepSearchingChanged = (view: KeepSearching, values: KeepSearchingSettings) => view.revision === 0 || !sameSettings(keepSearchingValues(view), values)

export async function saveKeepSearching(kind: ArrKind, view: KeepSearching, values: KeepSearchingSettings): Promise<void> {
  const problem = keepSearchingProblem(kind, values)
  if (problem) throw Error(problem)
  await requestJson(`/api/arr-servers/${view.server_id}/keep-searching`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision: view.revision, ...settingsOf(values) }),
  })
}

export async function searchNow(view: KeepSearching): Promise<void> {
  await requestJson(`/api/arr-servers/${view.server_id}/keep-searching/run`, { method: 'POST', retryAuthentication: false, body: '{}' })
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

export function describeInterval(minutes: number) {
  if (minutes % 1440 === 0) return minutes === 1440 ? 'day' : `${minutes / 1440} days`
  if (minutes % 60 === 0) return minutes === 60 ? 'hour' : `${minutes / 60} hours`
  return `${minutes} minutes`
}

/** One line saying what each run does, for the server card. */
export function describeKeepSearching(kind: ArrKind, s: KeepSearchingSettings) {
  const item = kind === 'radarr' ? 'movie' : s.search_by === 'show' ? 'show' : s.search_by === 'episode' ? 'episode' : 'season'
  const parts = [s.missing_per_run ? `${plural(s.missing_per_run, `missing ${item}`)}` : '', s.upgrades_per_run ? plural(s.upgrades_per_run, 'upgrade') : ''].filter(Boolean)
  return `${parts.join(' and ') || 'Nothing'} every ${describeInterval(s.interval_minutes)}, at most ${s.hourly_cap} an hour`
}

/** How many titles the runs searched for. */
export const searchedTitleCount = (runs: readonly Pick<KeepSearchingRun, 'titles'>[]) => runs.reduce((n, run) => n + run.titles.length, 0)

export const RUN_OUTCOMES: Record<KeepSearchingRun['code'], string> = {
  searched: 'Searched',
  nothing_to_search: 'Nothing to search',
  cap_reached: 'Hourly limit reached',
  queue_full: 'Download queue full',
  failed: 'Failed',
  stopped: 'Stopped',
}

export const KEEP_SEARCHING_STATES: Record<KeepSearchingState, string> = {
  off: 'Off',
  running: 'Searching now',
  paused: 'Paused while the server is off',
  scheduled: 'On',
}
