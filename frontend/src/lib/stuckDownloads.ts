import { requestJson } from '../util/apiClient'
import { parseOffsetTimestamp } from '../util/calendarDates'
import { overviewCount } from './arrAppsOverview'
import { describeInterval } from './keepSearching'
import { isDiscoverImage } from './discover'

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

/**
 * The movie, series or album a download is for, as the app reported it:
 * empty name and detail, and no poster, when it didn't. Detail is the year,
 * or the episode (S03E04) or season (S03).
 */
export type StuckMedia = { name: string; detail: string; poster_url: string | null }

/** A download with strikes, or one whose import failed; note: what the app said about it, or ''. */
export type StuckItem = StuckMedia & { title: string; strikes: number; failed_import: boolean; note: string; first_seen_at: string; checked_at: string }

export type StuckRemoval = StuckMedia & {
  title: string
  reason: 'stalled' | 'no_progress' | 'failed_import' | 'returned'
  outcome: 'removed' | 'would_remove' | 'gone' | 'failed' | 'unconfirmed'
  strikes: number
  occurred_at: string
  /** What the app said about it, or ''. */
  note: string
}

export type StuckState = 'off' | 'running' | 'paused' | 'scheduled'

export type StuckDownloads = StuckSettings & {
  app_id: number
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

/** What each removal outcome means, for the details dialog. */
export const STUCK_OUTCOME_NOTES: Record<StuckRemoval['outcome'], string> = {
  removed: 'Removed from the queue and the download client.',
  would_remove: 'A dry run: it would have been removed, but was only listed.',
  gone: 'It had already left the queue when MUM went to remove it.',
  failed: 'Removing it didn’t work, so it may still be in the queue.',
  unconfirmed: 'MUM asked to remove it but lost the connection before hearing back. It isn’t asked again.',
}

export const STUCK_STATES: Record<StuckState, string> = {
  off: 'Off',
  running: 'Checking now',
  paused: 'Paused while the app is off',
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

export function parseStuckRun(value: unknown): StuckRun {
  const r = value as StuckRun
  if (!r || !stamp(r.started_at) || !stamp(r.finished_at) || !count(r.checked) || !count(r.struck) || !count(r.removed) || !count(r.failed_imports) ||
    !Object.keys(STUCK_RUN_OUTCOMES).includes(r.code) || !text(r.message, 500))
    throw Error('Invalid Stuck downloads run')
  return { started_at: r.started_at, finished_at: r.finished_at, checked: r.checked, struck: r.struck, removed: r.removed, failed_imports: r.failed_imports, code: r.code, message: r.message }
}

function parseMedia(value: unknown): StuckMedia {
  const m = value as StuckMedia
  if (!text(m.name, 300) || !text(m.detail, 20) || !(m.poster_url === null || isDiscoverImage(m.poster_url))) throw Error('Invalid stuck download title')
  return { name: m.name, detail: m.detail, poster_url: m.poster_url }
}

function parseItem(value: unknown): StuckItem {
  const i = value as StuckItem
  if (!i || !text(i.title, 300) || !whole(i.strikes, [0, 10]) || typeof i.failed_import !== 'boolean' || !text(i.note, 300) || !stamp(i.first_seen_at) || !stamp(i.checked_at))
    throw Error('Invalid stuck download')
  return { title: i.title, strikes: i.strikes, failed_import: i.failed_import, note: i.note, first_seen_at: i.first_seen_at, checked_at: i.checked_at, ...parseMedia(i) }
}

export function parseStuckRemoval(value: unknown): StuckRemoval {
  const r = value as StuckRemoval
  if (!r || !text(r.title, 300) || !Object.keys(STUCK_REASONS).includes(r.reason) || !Object.keys(STUCK_OUTCOMES).includes(r.outcome) || !whole(r.strikes, [0, 10]) || !stamp(r.occurred_at) || !text(r.note, 300))
    throw Error('Invalid stuck download removal')
  return { title: r.title, reason: r.reason, outcome: r.outcome, strikes: r.strikes, occurred_at: r.occurred_at, note: r.note, ...parseMedia(r) }
}

export function parseStuckDownloads(value: unknown): StuckDownloads {
  const v = value as StuckDownloads
  if (!v || !Number.isSafeInteger(v.app_id) || v.app_id < 1 || !Number.isSafeInteger(v.revision) || v.revision < 0 || !validSettings(v) ||
    !Object.keys(STUCK_STATES).includes(v.state) || (v.next_run_at !== null && !stamp(v.next_run_at)) || (v.last_finished_at !== null && !stamp(v.last_finished_at)) ||
    !Array.isArray(v.runs) || v.runs.length > 10 || !Array.isArray(v.items) || v.items.length > 200 || !Array.isArray(v.removals) || v.removals.length > 20)
    throw Error('Invalid Stuck downloads settings')
  return { ...settingsOf(v), app_id: v.app_id, revision: v.revision, state: v.state, next_run_at: v.next_run_at, last_finished_at: v.last_finished_at,
    runs: v.runs.map(parseStuckRun), items: v.items.map(parseItem), removals: v.removals.map(parseStuckRemoval) }
}

export function parseStuckDownloadsList(value: unknown): StuckDownloads[] {
  const servers = (value as { apps?: unknown })?.apps
  if (!Array.isArray(servers) || servers.length > 1000) throw Error('Invalid Stuck downloads list')
  const parsed = servers.map(parseStuckDownloads)
  if (new Set(parsed.map((s) => s.app_id)).size !== parsed.length) throw Error('Repeated Stuck downloads app')
  return parsed
}

export const stuckValues = (view: StuckDownloads): StuckSettings => settingsOf(view)

/** Whether the values can be saved; returns the problem, or null. */
export const stuckProblem = (s: StuckSettings): string | null => (validSettings(s) ? null : 'Check the numbers: one is outside what’s allowed.')

const sameSettings = (a: StuckSettings, b: StuckSettings) => JSON.stringify(settingsOf(a)) === JSON.stringify(settingsOf(b))
export const stuckChanged = (view: StuckDownloads, values: StuckSettings) => view.revision === 0 || !sameSettings(stuckValues(view), values)

/** Whether the values differ from what's saved; defaults nobody changed don't count. */
export const stuckEdited = (view: StuckDownloads, values: StuckSettings) => !sameSettings(stuckValues(view), values)

/** Whether saving these values starts removing downloads that weren't being removed before. */
export const startsRemoving = (view: StuckDownloads, values: StuckSettings) =>
  values.enabled && !values.dry_run && (view.revision === 0 || !view.enabled || view.dry_run)

export async function saveStuckDownloads(view: StuckDownloads, values: StuckSettings): Promise<void> {
  const problem = stuckProblem(values)
  if (problem) throw Error(problem)
  await requestJson(`/api/arr-apps/${view.app_id}/stuck-downloads`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({ revision: view.revision, ...settingsOf(values) }),
  })
}

export async function checkStuckNow(view: Pick<StuckDownloads, 'app_id'>): Promise<void> {
  await requestJson(`/api/arr-apps/${view.app_id}/stuck-downloads/run`, { method: 'POST', retryAuthentication: false, body: '{}' })
}

/** One line saying what each check does, for the server card. */
export function describeStuckDownloads(s: StuckSettings) {
  const stuck = `downloads stuck for ${s.strikes === 1 ? '1 check' : `${s.strikes} checks in a row`}`
  const every = `every ${describeInterval(s.interval_minutes)}`
  if (s.dry_run) return `Lists ${stuck}, ${every}; nothing is removed`
  return `Removes ${stuck}${s.remove_failed_imports ? ' and failed imports' : ''}, ${every}${s.search_again ? ', and searches again' : ''}`
}

/** How close a download is to being removed, in a sentence or two, for the details dialog. */
export function stuckProgress(item: StuckItem, s: StuckSettings, appName: string): string {
  if (!s.enabled) return 'Nothing: Stuck downloads is off, so this is what the last check found and nothing is removed.'
  if (item.failed_import && !s.remove_failed_imports)
    return `Listed only: it stays in the queue until it’s sorted out in ${appName}, because Remove failed imports is off in settings.`
  const left = Math.max(1, s.strikes - item.strikes)
  const checks = `${item.strikes} of ${s.strikes} checks ${item.failed_import ? 'still not imported' : 'without progress'}.`
  const next = left === 1 ? 'One more check' : `${left} more checks`
  const then = s.dry_run ? 'it would be removed, but this is a dry run, so it’s only listed' : `it’s removed${s.search_again ? ', then a new copy is searched for' : ''}`
  return `${checks} ${next} like this and ${then}.`
}

/** Tags that start the technical part of a release name. */
const RELEASE_TAG = /\b(?:\d{3,4}p|4k|uhd|web(?:[ -]?dl|rip)?|blu[- ]?ray|bdrip|brrip|hdtv|dvdrip|remux|hdr|x26[45]|h ?26[45])\b/i

/** Separators and an opened bracket left at the end of a title. */
const TITLE_END = /[\s/:|([-]+$/

/**
 * The readable part of a release name: the title with its year, or with its
 * season and episode. A name it can't read comes back whole, with no detail.
 */
export function releaseName(title: string): { name: string; detail: string } {
  const text = title.replace(/[._]+/g, ' ').replace(/\s+/g, ' ').trim()
  const episode = /^(.+?) (S\d{1,2}(?:E\d{1,3})?)\b/i.exec(text)
  if (episode) return { name: episode[1], detail: episode[2].toUpperCase() }
  // A season written out: "Show Season 2 Complete", "Show / Season: 3 / …".
  const season = /^(.+?)[\s/:|-]+Season:? ?(\d{1,2})\b/i.exec(text)
  if (season && season[1].replace(TITLE_END, '')) return { name: season[1].replace(TITLE_END, ''), detail: `S${season[2].padStart(2, '0')}` }
  const tag = RELEASE_TAG.exec(text)
  const head = tag ? text.slice(0, tag.index) : text
  // The last year with a title before it: "Blade Runner 2049 2017" is from 2017.
  const years = [...head.matchAll(/\b(?:19|20)\d{2}\b/g)].filter((m) => m.index > 0)
  const year = years[years.length - 1]
  if (!year) return { name: title, detail: '' }
  return { name: text.slice(0, year.index).replace(TITLE_END, ''), detail: year[0] }
}

/** The name and year or episode to show: the app's, else read from the release name. */
export function stuckShownTitle(d: StuckMedia & { title: string }): { name: string; detail: string } {
  return d.name ? { name: d.name, detail: d.detail } : releaseName(d.title)
}

/** Downloads an app's checks found that need attention; none while it's off, as what it last found is out of date. */
export const attentionCount = (s: { state: StuckState; stuck: number; failed_imports: number } | undefined) => s && s.state !== 'off' ? s.stuck + s.failed_imports : 0

/** The settings on the app's pages, a line each. */
export const stuckFacts = (s: StuckSettings): { label: string; value: string }[] => [
  { label: 'Checks', value: `Every ${describeInterval(s.interval_minutes)}` },
  { label: s.dry_run ? 'Flagged after' : 'Removed after', value: s.strikes === 1 ? '1 check without progress' : `${s.strikes} checks without progress` },
  { label: 'Afterwards', value: s.dry_run ? 'Nothing, this is a dry run' : s.search_again ? 'Searches for a new copy' : 'Nothing' },
  { label: 'Failed imports', value: !s.remove_failed_imports ? 'Listed only' : s.dry_run ? 'Flagged too' : 'Removed too' },
]

/** Why a download needs attention, in one line for its row. */
export function attentionReason(item: StuckItem, s: StuckSettings, appName: string): string {
  if (item.failed_import) return item.note || `${appName} didn’t give a reason`
  const reason = item.note || 'No progress at the last checks'
  if (!s.enabled || s.strikes - item.strikes > 1) return reason
  return `${reason.replace(/\.$/, '')}. One more check and it’s ${s.dry_run ? 'flagged' : 'removed'}.`
}

/** Why a download was removed, or what else happened to it, in one line for its row. */
export function removalReason(r: StuckRemoval): string {
  const checks = r.strikes === 1 ? '1 check' : `${r.strikes} checks`
  const why = r.reason === 'returned' ? 'Came back after it was removed' : r.note || {
    stalled: `Stalled for ${checks}`, no_progress: `No progress for ${checks}`, failed_import: `Not imported for ${checks}`,
  }[r.reason]
  return r.outcome === 'removed' ? why : `${STUCK_OUTCOMES[r.outcome]}. ${why}`
}

/** What the last check found, and what was removed in 30 days; dashes before the first check and while it's off. */
export const stuckFigures = (s: { state: StuckState; last_finished_at: string | null; stuck: number; failed_imports: number; removed_30d: number; would_remove_30d: number } | undefined, dryRun: boolean) => {
  const checked = Boolean(s?.last_finished_at) && s?.state !== 'off'
  const figure = (label: string, n: number, warn: boolean) => ({ label, value: overviewCount(checked ? n : null), tint: !checked ? 'text-muted-foreground' : warn && n ? 'text-status-warning' : undefined })
  return [
    figure('Stuck', s?.stuck ?? 0, true),
    figure('Failed imports', s?.failed_imports ?? 0, true),
    figure(dryRun ? 'Flagged (30d)' : 'Removed (30d)', (dryRun ? s?.would_remove_30d : s?.removed_30d) ?? 0, false),
  ]
}
