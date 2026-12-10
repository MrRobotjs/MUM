import { requestJson } from '../util/apiClient'
import { parseOffsetTimestamp } from '../util/calendarDates'
import { describeInterval } from './keepSearching'

export type StuckSettings = {
  enabled: boolean
  /** Lists what would be removed without removing anything. */
  dry_run: boolean
  /** Checks in a row a download must be stuck before it's removed. */
  strikes: number
  max_size_gb: number
  max_download_minutes: number
  search_again: boolean
  remove_failed_imports: boolean
  interval_minutes: number
}

export type StuckRun = {
  started_at: string
  finished_at: string
  checked: number
  struck: number
  removed: number
  failed_imports: number
  code: 'checked' | 'removed' | 'failed' | 'stopped'
  message: string
}

/** A download with strikes, or one whose import failed. */
export type StuckItem = { title: string; strikes: number; failed_import: boolean }

export type StuckRemoval = {
  title: string
  reason: 'stalled' | 'no_progress' | 'failed_import' | 'returned'
  outcome: 'removed' | 'would_remove' | 'gone' | 'failed' | 'unconfirmed'
  strikes: number
  occurred_at: string
}

export type StuckState = 'off' | 'running' | 'paused' | 'scheduled'

export type StuckDownloads = StuckSettings & {
  server_id: number
  /** 0 until the settings are first saved; the values are then the defaults. */
  revision: number
  state: StuckState
  next_run_at: string | null
  last_finished_at: string | null
  runs: StuckRun[]
  items: StuckItem[]
  removals: StuckRemoval[]
}

/** The limits the server accepts for each number. */
export const STUCK_LIMITS = {
  strikes: [1, 10],
  max_size_gb: [1, 1000],
  max_download_minutes: [0, 10080],
  interval_minutes: [5, 1440],
} as const

export const STUCK_RUN_OUTCOMES: Record<StuckRun['code'], string> = {
  checked: 'Checked',
  removed: 'Removed downloads',
  failed: 'Failed',
  stopped: 'Stopped',
}

export const STUCK_REASONS: Record<StuckRemoval['reason'], string> = {
  stalled: 'Stalled',
  no_progress: 'No progress',
  failed_import: 'Import failed',
  returned: 'Grabbed again',
}

export const STUCK_OUTCOMES: Record<StuckRemoval['outcome'], string> = {
  removed: 'Removed',
  would_remove: 'Would remove',
  gone: 'Already gone',
  failed: 'Couldn’t remove',
  unconfirmed: 'Not confirmed',
}

export const STUCK_STATES: Record<StuckState, string> = {
  off: 'Off',
  running: 'Checking now',
  paused: 'Paused while the server is off',
  scheduled: 'On',
}

const whole = (v: unknown, [min, max]: readonly [number, number]) => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const stamp = (v: unknown) => typeof v === 'string' && v.length <= 64 && parseOffsetTimestamp(v) !== null
const text = (v: unknown, max: number) => typeof v === 'string' && v.length <= max
const count = (v: unknown) => whole(v, [0, 1_000_000])
const L = STUCK_LIMITS

function validSettings(s: StuckSettings) {
  return typeof s.enabled === 'boolean' && typeof s.dry_run === 'boolean' && typeof s.search_again === 'boolean' && typeof s.remove_failed_imports === 'boolean' &&
    whole(s.strikes, L.strikes) && whole(s.max_size_gb, L.max_size_gb) && whole(s.max_download_minutes, L.max_download_minutes) && whole(s.interval_minutes, L.interval_minutes)
}

const settingsOf = (s: StuckSettings): StuckSettings => ({
  enabled: s.enabled, dry_run: s.dry_run, strikes: s.strikes, max_size_gb: s.max_size_gb, max_download_minutes: s.max_download_minutes,
  search_again: s.search_again, remove_failed_imports: s.remove_failed_imports, interval_minutes: s.interval_minutes,
})

function parseRun(value: unknown): StuckRun {
  const r = value as StuckRun
  if (!r || !stamp(r.started_at) || !stamp(r.finished_at) || !count(r.checked) || !count(r.struck) || !count(r.removed) || !count(r.failed_imports) ||
    !Object.keys(STUCK_RUN_OUTCOMES).includes(r.code) || !text(r.message, 500))
    throw Error('Invalid Stuck downloads run')
  return { started_at: r.started_at, finished_at: r.finished_at, checked: r.checked, struck: r.struck, removed: r.removed, failed_imports: r.failed_imports, code: r.code, message: r.message }
}

function parseItem(value: unknown): StuckItem {
  const i = value as StuckItem
  if (!i || !text(i.title, 300) || !whole(i.strikes, [0, 10]) || typeof i.failed_import !== 'boolean') throw Error('Invalid stuck download')
  return { title: i.title, strikes: i.strikes, failed_import: i.failed_import }
}

function parseRemoval(value: unknown): StuckRemoval {
  const r = value as StuckRemoval
  if (!r || !text(r.title, 300) || !Object.keys(STUCK_REASONS).includes(r.reason) || !Object.keys(STUCK_OUTCOMES).includes(r.outcome) || !whole(r.strikes, [0, 10]) || !stamp(r.occurred_at))
    throw Error('Invalid stuck download removal')
  return { title: r.title, reason: r.reason, outcome: r.outcome, strikes: r.strikes, occurred_at: r.occurred_at }
}

export function parseStuckDownloads(value: unknown): StuckDownloads {
  const v = value as StuckDownloads
  if (!v || !Number.isSafeInteger(v.server_id) || v.server_id < 1 || !Number.isSafeInteger(v.revision) || v.revision < 0 || !validSettings(v) ||
    !Object.keys(STUCK_STATES).includes(v.state) || (v.next_run_at !== null && !stamp(v.next_run_at)) || (v.last_finished_at !== null && !stamp(v.last_finished_at)) ||
    !Array.isArray(v.runs) || v.runs.length > 10 || !Array.isArray(v.items) || v.items.length > 50 || !Array.isArray(v.removals) || v.removals.length > 20)
    throw Error('Invalid Stuck downloads settings')
  return { ...settingsOf(v), server_id: v.server_id, revision: v.revision, state: v.state, next_run_at: v.next_run_at, last_finished_at: v.last_finished_at,
    runs: v.runs.map(parseRun), items: v.items.map(parseItem), removals: v.removals.map(parseRemoval) }
}

export function parseStuckDownloadsList(value: unknown): StuckDownloads[] {
  const servers = (value as { servers?: unknown })?.servers
  if (!Array.isArray(servers) || servers.length > 1000) throw Error('Invalid Stuck downloads list')
  const parsed = servers.map(parseStuckDownloads)
  if (new Set(parsed.map((s) => s.server_id)).size !== parsed.length) throw Error('Repeated Stuck downloads server')
  return parsed
}

export const stuckValues = (view: StuckDownloads): StuckSettings => settingsOf(view)

/** Whether the values can be saved; returns the problem, or null. */
export const stuckProblem = (s: StuckSettings): string | null => (validSettings(s) ? null : 'Check the numbers: one is outside what’s allowed.')

const sameSettings = (a: StuckSettings, b: StuckSettings) => JSON.stringify(settingsOf(a)) === JSON.stringify(settingsOf(b))
export const stuckChanged = (view: StuckDownloads, values: StuckSettings) => view.revision === 0 || !sameSettings(stuckValues(view), values)

/** Whether saving these values starts removing downloads that weren't being removed before. */
export const startsRemoving = (view: StuckDownloads, values: StuckSettings) =>
  values.enabled && !values.dry_run && (view.revision === 0 || !view.enabled || view.dry_run)

export async function saveStuckDownloads(view: StuckDownloads, values: StuckSettings): Promise<void> {
  const problem = stuckProblem(values)
  if (problem) throw Error(problem)
  await requestJson(`/api/arr-servers/${view.server_id}/stuck-downloads`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision: view.revision, ...settingsOf(values) }),
  })
}

export async function checkStuckNow(view: StuckDownloads): Promise<void> {
  await requestJson(`/api/arr-servers/${view.server_id}/stuck-downloads/run`, { method: 'POST', retryAuthentication: false, body: '{}' })
}

/** One line saying what each check does, for the server card. */
export function describeStuckDownloads(s: StuckSettings) {
  const stuck = `downloads stuck for ${s.strikes === 1 ? '1 check' : `${s.strikes} checks in a row`}`
  const every = `every ${describeInterval(s.interval_minutes)}`
  if (s.dry_run) return `Lists ${stuck}, ${every}; nothing is removed`
  return `Removes ${stuck}${s.remove_failed_imports ? ' and failed imports' : ''}, ${every}${s.search_again ? ', and searches again' : ''}`
}
