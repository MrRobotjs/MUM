import { faArrowUp, faBullseye, faInbox, faMagnifyingGlass, type IconDefinition } from '@fortawesome/free-solid-svg-icons'
import { requestJson } from '../util/apiClient'
import type { ArrKind } from './arrApps'
import { parseOffsetTimestamp } from '../util/calendarDates'

/** How Sonarr searches: one episode at a time, or the episode's season. Radarr always searches per movie. */
export const SEARCH_MODES = [
  { value: 'episode', label: 'Episode search (default)' },
  { value: 'season_context', label: 'Season-context search (advanced)' },
] as const

/** How Lidarr searches: one album at a time, or all of the artist's albums. */
export const ALBUM_SEARCH_MODES = [
  { value: 'album', label: 'Album search (default)' },
  { value: 'artist_context', label: 'Artist-context search (advanced)' },
] as const

export const SEARCH_ORDERS = [
  { value: 'random', label: 'Random (default)' },
  { value: 'chronological', label: 'Chronological' },
] as const

/**
 * One app's Keep searching settings: three passes (missing, below cutoff,
 * upgrades), each with its own batch, cooldown, rolling-hour cap (0 means no
 * cap) and tag filter, and what applies to them all. Tag filters hold the
 * app's tag IDs.
 */
export type KeepSearchingSettings = {
  enabled: boolean
  missing_enabled: boolean
  batch_size: number
  sleep_interval_mins: number
  hourly_cap: number
  cooldown_days: number
  post_release_grace_hrs: number
  missing_hot_retry_window_hrs: number
  missing_hot_retry_interval_hrs: number
  queue_limit: number
  allowed_time_window: string
  search_order: string
  tag_filter_include: number[]
  tag_filter_exclude: number[]
  tag_filter_missing_exclude: number[]
  sonarr_search_mode: string
  cutoff_enabled: boolean
  cutoff_batch_size: number
  cutoff_cooldown_days: number
  cutoff_hourly_cap: number
  tag_filter_cutoff_exclude: number[]
  upgrade_enabled: boolean
  upgrade_batch_size: number
  upgrade_cooldown_days: number
  upgrade_hourly_cap: number
  tag_filter_upgrade_exclude: number[]
  upgrade_sonarr_search_mode: string
  upgrade_series_window_size: number
  lidarr_search_mode: string
  upgrade_lidarr_search_mode: string
}

export type KeepSearchingRun = {
  started_at: string
  finished_at: string
  missing_searched: number
  upgrades_searched: number
  code: 'searched' | 'nothing_to_search' | 'cap_reached' | 'queue_full' | 'outside_window' | 'failed' | 'stopped'
  message: string
  titles: string[]
}

export type KeepSearchingState = 'off' | 'running' | 'paused' | 'scheduled'

export type KeepSearching = KeepSearchingSettings & {
  app_id: number
  /** 0 until the settings are first saved; the values are then the defaults. */
  revision: number
  state: KeepSearchingState
  next_run_at: string | null
  last_finished_at: string | null
  searches_24h: number
  /** Each search's sends in the last hour, against its hourly cap. */
  searches_1h: Record<KeepSearchingPass, number>
  runs: KeepSearchingRun[]
}

export type KeepSearchingPass = 'missing' | 'cutoff' | 'upgrade'

/** The limits the server accepts for each number. Upgrade batch and cap above 5, and cooldown below 7, are held to those. */
export const KEEP_SEARCHING_LIMITS = {
  batch_size: [1, 250],
  sleep_interval_mins: [1, 525600],
  hourly_cap: [0, 10000],
  cooldown_days: [0, 3650],
  post_release_grace_hrs: [0, 8760],
  missing_hot_retry_window_hrs: [0, 8760],
  missing_hot_retry_interval_hrs: [0, 8760],
  queue_limit: [0, 10000],
  cutoff_batch_size: [1, 250],
  cutoff_cooldown_days: [0, 3650],
  cutoff_hourly_cap: [0, 10000],
  upgrade_batch_size: [1, 250],
  upgrade_cooldown_days: [0, 3650],
  upgrade_hourly_cap: [0, 10000],
  upgrade_series_window_size: [1, 100],
} as const

export type KeepSearchingNumber = keyof typeof KEEP_SEARCHING_LIMITS
export type KeepSearchingTagFilter = 'tag_filter_include' | 'tag_filter_exclude' | 'tag_filter_missing_exclude' | 'tag_filter_cutoff_exclude' | 'tag_filter_upgrade_exclude'
const TAG_FILTERS: KeepSearchingTagFilter[] = ['tag_filter_include', 'tag_filter_exclude', 'tag_filter_missing_exclude', 'tag_filter_cutoff_exclude', 'tag_filter_upgrade_exclude']
const NUMBERS = Object.keys(KEEP_SEARCHING_LIMITS) as KeepSearchingNumber[]

/** What a new app starts with. */
export const KEEP_SEARCHING_DEFAULTS: KeepSearchingSettings = {
  enabled: false, missing_enabled: true, batch_size: 2, sleep_interval_mins: 30, hourly_cap: 4, cooldown_days: 14,
  post_release_grace_hrs: 6, missing_hot_retry_window_hrs: 0, missing_hot_retry_interval_hrs: 2, queue_limit: 0, allowed_time_window: '', search_order: 'random',
  tag_filter_include: [], tag_filter_exclude: [], tag_filter_missing_exclude: [], sonarr_search_mode: 'episode',
  cutoff_enabled: false, cutoff_batch_size: 1, cutoff_cooldown_days: 21, cutoff_hourly_cap: 1, tag_filter_cutoff_exclude: [],
  upgrade_enabled: false, upgrade_batch_size: 1, upgrade_cooldown_days: 90, upgrade_hourly_cap: 1, tag_filter_upgrade_exclude: [],
  upgrade_sonarr_search_mode: 'episode', upgrade_series_window_size: 5,
  lidarr_search_mode: 'album', upgrade_lidarr_search_mode: 'album',
}

const PASSES: KeepSearchingPass[] = ['missing', 'cutoff', 'upgrade']
const RUN_CODES = ['searched', 'nothing_to_search', 'cap_reached', 'queue_full', 'outside_window', 'failed', 'stopped']
const STATES = ['off', 'running', 'paused', 'scheduled']

const whole = (v: unknown, [min, max]: readonly [number, number]) => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const stamp = (v: unknown) => typeof v === 'string' && v.length <= 64 && parseOffsetTimestamp(v) !== null
const tagList = (v: unknown) => Array.isArray(v) && v.length <= 32 && v.every((t) => Number.isSafeInteger(t) && t > 0) && new Set(v).size === v.length

function validSettings(s: KeepSearchingSettings) {
  return ['enabled', 'missing_enabled', 'cutoff_enabled', 'upgrade_enabled'].every((k) => typeof s[k as keyof KeepSearchingSettings] === 'boolean') &&
    NUMBERS.every((k) => whole(s[k], KEEP_SEARCHING_LIMITS[k])) && TAG_FILTERS.every((k) => tagList(s[k])) &&
    typeof s.allowed_time_window === 'string' && s.allowed_time_window.length <= 200 && SEARCH_ORDERS.some((o) => o.value === s.search_order) &&
    SEARCH_MODES.some((o) => o.value === s.sonarr_search_mode) && SEARCH_MODES.some((o) => o.value === s.upgrade_sonarr_search_mode) &&
    ALBUM_SEARCH_MODES.some((o) => o.value === s.lidarr_search_mode) && ALBUM_SEARCH_MODES.some((o) => o.value === s.upgrade_lidarr_search_mode)
}

const settingsOf = (s: KeepSearchingSettings): KeepSearchingSettings => ({
  enabled: s.enabled, missing_enabled: s.missing_enabled, batch_size: s.batch_size, sleep_interval_mins: s.sleep_interval_mins, hourly_cap: s.hourly_cap,
  cooldown_days: s.cooldown_days, post_release_grace_hrs: s.post_release_grace_hrs, missing_hot_retry_window_hrs: s.missing_hot_retry_window_hrs,
  missing_hot_retry_interval_hrs: s.missing_hot_retry_interval_hrs, queue_limit: s.queue_limit, allowed_time_window: s.allowed_time_window, search_order: s.search_order,
  tag_filter_include: [...s.tag_filter_include], tag_filter_exclude: [...s.tag_filter_exclude], tag_filter_missing_exclude: [...s.tag_filter_missing_exclude],
  sonarr_search_mode: s.sonarr_search_mode, cutoff_enabled: s.cutoff_enabled, cutoff_batch_size: s.cutoff_batch_size, cutoff_cooldown_days: s.cutoff_cooldown_days,
  cutoff_hourly_cap: s.cutoff_hourly_cap, tag_filter_cutoff_exclude: [...s.tag_filter_cutoff_exclude], upgrade_enabled: s.upgrade_enabled,
  upgrade_batch_size: s.upgrade_batch_size, upgrade_cooldown_days: s.upgrade_cooldown_days, upgrade_hourly_cap: s.upgrade_hourly_cap,
  tag_filter_upgrade_exclude: [...s.tag_filter_upgrade_exclude], upgrade_sonarr_search_mode: s.upgrade_sonarr_search_mode, upgrade_series_window_size: s.upgrade_series_window_size,
  lidarr_search_mode: s.lidarr_search_mode, upgrade_lidarr_search_mode: s.upgrade_lidarr_search_mode,
})

export function parseKeepSearchingRun(value: unknown): KeepSearchingRun {
  const r = value as KeepSearchingRun
  if (!r || !stamp(r.started_at) || !stamp(r.finished_at) || !whole(r.missing_searched, [0, 10000]) || !whole(r.upgrades_searched, [0, 10000]) ||
    !RUN_CODES.includes(r.code) || typeof r.message !== 'string' || r.message.length > 200 ||
    !Array.isArray(r.titles) || r.titles.length > 100 || !r.titles.every((t) => typeof t === 'string' && t.length <= 300))
    throw Error('Invalid Keep searching run')
  return { started_at: r.started_at, finished_at: r.finished_at, missing_searched: r.missing_searched, upgrades_searched: r.upgrades_searched, code: r.code, message: r.message, titles: [...r.titles] }
}

export function parseKeepSearching(value: unknown): KeepSearching {
  const v = value as KeepSearching
  if (!v || !Number.isSafeInteger(v.app_id) || v.app_id < 1 || !Number.isSafeInteger(v.revision) || v.revision < 0 || !validSettings(v) ||
    !STATES.includes(v.state) || (v.next_run_at !== null && !stamp(v.next_run_at)) || (v.last_finished_at !== null && !stamp(v.last_finished_at)) ||
    !Number.isSafeInteger(v.searches_24h) || v.searches_24h < 0 || !v.searches_1h || !PASSES.every((p) => whole(v.searches_1h[p], [0, 1_000_000])) ||
    !Array.isArray(v.runs) || v.runs.length > 10)
    throw Error('Invalid Keep searching settings')
  return { ...settingsOf(v), app_id: v.app_id, revision: v.revision, state: v.state, next_run_at: v.next_run_at, last_finished_at: v.last_finished_at,
    searches_24h: v.searches_24h, searches_1h: { missing: v.searches_1h.missing, cutoff: v.searches_1h.cutoff, upgrade: v.searches_1h.upgrade }, runs: v.runs.map(parseKeepSearchingRun) }
}

export function parseKeepSearchingList(value: unknown): KeepSearching[] {
  const servers = (value as { apps?: unknown })?.apps
  if (!Array.isArray(servers) || servers.length > 1001) throw Error('Invalid Keep searching list')
  const parsed = servers.map(parseKeepSearching)
  if (new Set(parsed.map((s) => s.app_id)).size !== parsed.length) throw Error('Repeated Keep searching app')
  return parsed
}

export const keepSearchingValues = (view: KeepSearching): KeepSearchingSettings => settingsOf(view)

/**
 * What's wrong with an Allowed Search Window, or null: comma-separated
 * HH:MM-HH:MM ranges of the server's local time (a range may run over
 * midnight); blank means any time. The server checks the same rules.
 */
export function allowedWindowProblem(spec: string): string | null {
  const trimmed = spec.trim()
  if (!trimmed) return null
  const pieces = trimmed.split(',')
  if (pieces.length > 24) return 'Use at most 24 time ranges.'
  for (const raw of pieces) {
    const piece = raw.trim()
    if (!piece) return 'Empty time range in the search window.'
    const m = /^(\d{2}):(\d{2})-(\d{2}):(\d{2})$/.exec(piece)
    if (!m) return `Invalid time range "${piece}". Use HH:MM-HH:MM, for example 09:00-23:00.`
    const [sh, sm, eh, em] = m.slice(1).map(Number)
    if (sh > 23 || eh > 23 || sm > 59 || em > 59) return `Out-of-range time in "${piece}". Hours 00-23, minutes 00-59.`
    if (sh * 60 + sm === eh * 60 + em) return `Time range "${piece}" has no length (start equals end).`
  }
  return null
}

/** Whether the values can be saved; returns the first problem, or null. */
export function keepSearchingProblem(s: KeepSearchingSettings): string | null {
  if (typeof s.allowed_time_window === 'string' && s.allowed_time_window.length > 200) return 'Keep the search window to 200 characters.'
  if (!validSettings(s)) return 'Check the numbers: one is outside what’s allowed.'
  const window = allowedWindowProblem(s.allowed_time_window)
  if (window) return window
  if (s.enabled && !s.missing_enabled && !s.cutoff_enabled && !s.upgrade_enabled) return 'Turn on at least one search: missing, cutoff or upgrade.'
  return null
}

const sameSettings = (a: KeepSearchingSettings, b: KeepSearchingSettings) => JSON.stringify(settingsOf(a)) === JSON.stringify(settingsOf(b))

/** Whether the values differ from what's saved; defaults nobody changed don't count. */
export const keepSearchingEdited = (view: KeepSearching, values: KeepSearchingSettings) => !sameSettings(keepSearchingValues(view), values)

export async function saveKeepSearching(view: KeepSearching, values: KeepSearchingSettings): Promise<void> {
  const problem = keepSearchingProblem(values)
  if (problem) throw Error(problem)
  await requestJson(`/api/arr-apps/${view.app_id}/keep-searching`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision: view.revision, ...settingsOf(values) }),
  })
}

export async function searchNow(view: Pick<KeepSearching, 'app_id'>): Promise<void> {
  await requestJson(`/api/arr-apps/${view.app_id}/keep-searching/run`, { method: 'POST', retryAuthentication: false, body: '{}' })
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

export function describeInterval(minutes: number) {
  if (minutes % 1440 === 0) return minutes === 1440 ? 'day' : `${minutes / 1440} days`
  if (minutes % 60 === 0) return minutes === 60 ? 'hour' : `${minutes / 60} hours`
  return `${minutes} minutes`
}

/** One line saying what each run does, for the app card. */
export function describeKeepSearching(kind: ArrKind, s: KeepSearchingSettings) {
  const item = {
    radarr: 'movie',
    sonarr: s.sonarr_search_mode === 'season_context' ? 'season' : 'episode',
    lidarr: s.lidarr_search_mode === 'artist_context' ? 'artist' : 'album',
  }[kind]
  const parts = [
    s.missing_enabled ? plural(s.batch_size, `missing ${item}`) : '',
    s.cutoff_enabled ? `${s.cutoff_batch_size} below cutoff` : '',
    s.upgrade_enabled ? plural(Math.min(s.upgrade_batch_size, 5), 'upgrade') : '',
  ].filter(Boolean)
  return `${parts.join(' and ') || 'Nothing'} every ${describeInterval(s.sleep_interval_mins)}`
}

/** The settings on the app's pages, a line each. */
export function keepSearchingFacts(s: KeepSearchingSettings): { label: string; value: string }[] {
  const days = (n: number) => n ? plural(n, 'day') : 'none'
  const cooldowns = [s.missing_enabled ? days(s.cooldown_days) : '', s.cutoff_enabled ? `cutoff ${days(s.cutoff_cooldown_days)}` : '', s.upgrade_enabled ? `upgrades ${days(Math.max(s.upgrade_cooldown_days, 7))}` : ''].filter(Boolean).join(', ')
  return [
    { label: 'Runs', value: `Every ${describeInterval(s.sleep_interval_mins)}${s.missing_enabled ? `, ${s.batch_size} at a time` : ''}` },
    ...(s.allowed_time_window ? [{ label: 'Only between', value: s.allowed_time_window }] : []),
    { label: 'Cooldown', value: cooldowns ? cooldowns[0].toUpperCase() + cooldowns.slice(1) : 'None' },
    { label: 'After release', value: s.post_release_grace_hrs ? `Waits ${plural(s.post_release_grace_hrs, 'hour')}` : 'No wait' },
    { label: 'Better quality', value: s.cutoff_enabled && s.upgrade_enabled ? 'Cutoff and upgrades' : s.cutoff_enabled ? 'Cutoff' : s.upgrade_enabled ? 'Upgrades' : 'Not searched' },
  ]
}

export type KeepSearchingBudget = { pass: KeepSearchingPass; label: string; used: number; cap: number }

/**
 * The hourly budget of each search that is on and has a cap (0 means no cap),
 * for the activity card. The upgrade cap is held to 5, as the server does.
 */
export function keepSearchingBudgets(view: KeepSearching): KeepSearchingBudget[] {
  if (!view.enabled) return []
  const passes: [KeepSearchingPass, string, boolean, number][] = [
    ['missing', 'Missing', view.missing_enabled, view.hourly_cap],
    ['cutoff', 'Cutoff', view.cutoff_enabled, view.cutoff_hourly_cap],
    ['upgrade', 'Upgrade', view.upgrade_enabled, Math.min(view.upgrade_hourly_cap, 5)],
  ]
  return passes.filter(([, , on, cap]) => on && cap > 0).map(([pass, label, , cap]) => ({ pass, label, used: view.searches_1h[pass], cap }))
}

/** Where a searched title came from: one of the searches, or a request. */
export type SearchedFrom = KeepSearchingPass | 'request'

/** One icon per search, wherever searched titles are listed. */
export const PASS_ICONS: Record<SearchedFrom, IconDefinition> = { missing: faMagnifyingGlass, cutoff: faBullseye, upgrade: faArrowUp, request: faInbox }
export const PASS_NAMES: Record<SearchedFrom, string> = { missing: 'Missing', cutoff: 'Cutoff', upgrade: 'Upgrade', request: 'Request' }
/** Each search's icon colour, matching its part of the Overview's library bar. */
export const PASS_TINTS: Record<SearchedFrom, string> = {
  missing: 'text-sky-600 dark:text-sky-400',
  cutoff: 'text-amber-600 dark:text-amber-400',
  upgrade: 'text-violet-600 dark:text-violet-400',
  request: 'text-rose-600 dark:text-rose-400',
}

/** A run log title split into the title and where it came from. */
export function splitRunTitle(title: string): { title: string; pass: SearchedFrom } {
  for (const pass of ['request', 'cutoff', 'upgrade'] as const) {
    if (title.endsWith(` (${pass})`)) return { title: title.slice(0, -(pass.length + 3)), pass }
  }
  return { title, pass: 'missing' }
}

export const RUN_OUTCOMES: Record<KeepSearchingRun['code'], string> = {
  searched: 'Searched',
  nothing_to_search: 'Nothing to search',
  cap_reached: 'Hourly limit reached',
  queue_full: 'Download queue full',
  outside_window: 'Outside the search window',
  failed: 'Failed',
  stopped: 'Stopped',
}

/** The time left until next, down to the second, such as 5m 20s. */
export function runCountdown(next: string, now: number): string {
  const seconds = Math.max(0, Math.ceil((Date.parse(next) - now) / 1000))
  const hours = Math.floor(seconds / 3600), minutes = Math.floor(seconds % 3600 / 60), rest = seconds % 60
  return hours ? `${hours}h ${minutes}m ${rest}s` : minutes ? `${minutes}m ${rest}s` : `${rest}s`
}

/** When a scheduled run comes, such as "Next run in 5m 20s". */
export const nextRunText = (next: string | null, now: number, run = 'run') =>
  !next ? 'Scheduled' : Date.parse(next) <= now ? 'Due now' : `Next ${run} in ${runCountdown(next, now)}`

export const KEEP_SEARCHING_STATES: Record<KeepSearchingState, string> = {
  off: 'Off',
  running: 'Searching now',
  paused: 'Paused while the app is off',
  scheduled: 'On',
}
