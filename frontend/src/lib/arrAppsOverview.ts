import { isArrKind, type ArrKind } from './arrApps'
import { nextRunText } from './keepSearching'
import { parseOffsetTimestamp } from '../util/calendarDates'

/** Where a searched title came from: a Keep searching pass, or a request. */
export type OverviewPass = 'missing' | 'cutoff' | 'upgrade' | 'request'

export type OverviewLibrary = {
  tracked: number
  eligible: number
  /** In a cooldown: the three cooldown parts together. */
  gated: number
  unreleased: number
  missing_cooldown: number
  cutoff_cooldown: number
  upgrade_cooldown: number
}

export type OverviewRecent = { title: string; pass: OverviewPass; app_id: number; app_name: string; app_type: ArrKind; is_4k: boolean; searched_at: string }
export type OverviewCooldown = { title: string; pass: Exclude<OverviewPass, 'request'>; ready_at: string }
export type OverviewChipValues = {
  sleep_interval_mins: number
  batch_size: number
  hourly_cap: number
  cooldown_days: number
  post_release_grace_hrs: number
  upgrade_cooldown_days: number | null
  cutoff_enabled: boolean
}

export type OverviewApp = {
  app_id: number
  name: string
  type: ArrKind
  is_4k: boolean
  /** Keep searching is on for the app. */
  enabled: boolean
  /** The app itself is on. */
  app_enabled: boolean
  /** This app's part of the library health; null until the first run. */
  library: OverviewLibrary | null
  /** Null until the first run. */
  wanted: number | null
  eligible: number | null
  searched: number
  cooldown_total: number
  cooldown_next: OverviewCooldown[]
  hourly_used: number
  /** 0 means no cap. */
  hourly_cap: number
  chips: OverviewChipValues
  last_search_at: string | null
  next_run_at: string | null
  running: boolean
}

export type Overview = {
  checked_at: string
  apps_on: number
  apps_total: number
  last_search_at: string | null
  library: OverviewLibrary
  recent: OverviewRecent[]
  apps: OverviewApp[]
}

const count = (v: unknown) => Number.isSafeInteger(v) && (v as number) >= 0 && (v as number) <= 100_000_000
const stamp = (v: unknown) => typeof v === 'string' && v.length <= 64 && parseOffsetTimestamp(v) !== null
const maybeStamp = (v: unknown) => v === null || stamp(v)
const text = (v: unknown, max: number) => typeof v === 'string' && v.length <= max
const PASSES = ['missing', 'cutoff', 'upgrade', 'request']

function parseLibrary(value: unknown): OverviewLibrary {
  const l = value as OverviewLibrary
  const keys = ['tracked', 'eligible', 'gated', 'unreleased', 'missing_cooldown', 'cutoff_cooldown', 'upgrade_cooldown'] as const
  if (!l || !keys.every((k) => count(l[k])) || l.gated !== l.missing_cooldown + l.cutoff_cooldown + l.upgrade_cooldown ||
    l.tracked !== l.eligible + l.gated + l.unreleased)
    throw Error('Invalid library health')
  return { tracked: l.tracked, eligible: l.eligible, gated: l.gated, unreleased: l.unreleased, missing_cooldown: l.missing_cooldown, cutoff_cooldown: l.cutoff_cooldown, upgrade_cooldown: l.upgrade_cooldown }
}

function parseRecent(value: unknown): OverviewRecent {
  const r = value as OverviewRecent
  if (!r || !text(r.title, 300) || !PASSES.includes(r.pass) || !Number.isSafeInteger(r.app_id) || r.app_id < 1 || !text(r.app_name, 200) ||
    !isArrKind(r.app_type) || typeof r.is_4k !== 'boolean' || !stamp(r.searched_at))
    throw Error('Invalid recent search')
  return { title: r.title, pass: r.pass, app_id: r.app_id, app_name: r.app_name, app_type: r.app_type, is_4k: r.is_4k, searched_at: r.searched_at }
}

function parseApp(value: unknown): OverviewApp {
  const a = value as OverviewApp
  const c = a?.chips
  const next = a?.cooldown_next
  if (!a || !Number.isSafeInteger(a.app_id) || a.app_id < 1 || !text(a.name, 200) || !isArrKind(a.type) || typeof a.is_4k !== 'boolean' ||
    typeof a.enabled !== 'boolean' || typeof a.app_enabled !== 'boolean' || typeof a.running !== 'boolean' ||
    !(a.wanted === null || count(a.wanted)) || !(a.eligible === null || count(a.eligible)) || (a.wanted === null) !== (a.eligible === null) || (a.wanted === null) !== (a.library === null) ||
    !count(a.searched) || !count(a.cooldown_total) || !count(a.hourly_used) || !count(a.hourly_cap) || !maybeStamp(a.last_search_at) || !maybeStamp(a.next_run_at) ||
    !Array.isArray(next) || next.length > 3 || !next.every((n) => n && text(n.title, 300) && ['missing', 'cutoff', 'upgrade'].includes(n.pass) && stamp(n.ready_at)) ||
    !c || !['sleep_interval_mins', 'batch_size', 'hourly_cap', 'cooldown_days', 'post_release_grace_hrs'].every((k) => count(c[k as keyof OverviewChipValues])) ||
    !(c.upgrade_cooldown_days === null || count(c.upgrade_cooldown_days)) || typeof c.cutoff_enabled !== 'boolean')
    throw Error('Invalid overview app')
  return {
    app_id: a.app_id, name: a.name, type: a.type, is_4k: a.is_4k, enabled: a.enabled, app_enabled: a.app_enabled, library: a.library === null ? null : parseLibrary(a.library), wanted: a.wanted, eligible: a.eligible,
    searched: a.searched, cooldown_total: a.cooldown_total, cooldown_next: next.map((n) => ({ title: n.title, pass: n.pass, ready_at: n.ready_at })),
    hourly_used: a.hourly_used, hourly_cap: a.hourly_cap,
    chips: { sleep_interval_mins: c.sleep_interval_mins, batch_size: c.batch_size, hourly_cap: c.hourly_cap, cooldown_days: c.cooldown_days,
      post_release_grace_hrs: c.post_release_grace_hrs, upgrade_cooldown_days: c.upgrade_cooldown_days, cutoff_enabled: c.cutoff_enabled },
    last_search_at: a.last_search_at, next_run_at: a.next_run_at, running: a.running,
  }
}

export function parseOverview(value: unknown): Overview {
  const v = value as Overview
  if (!v || !stamp(v.checked_at) || !count(v.apps_on) || !count(v.apps_total) || v.apps_on > v.apps_total || !maybeStamp(v.last_search_at) ||
    !Array.isArray(v.recent) || v.recent.length > 5 || !Array.isArray(v.apps) || v.apps.length !== v.apps_total || v.apps.length > 1001)
    throw Error('Invalid Arr Apps overview')
  const apps = v.apps.map(parseApp)
  if (new Set(apps.map((a) => a.app_id)).size !== apps.length) throw Error('Repeated overview app')
  return { checked_at: v.checked_at, apps_on: v.apps_on, apps_total: v.apps_total, last_search_at: v.last_search_at, library: parseLibrary(v.library),
    recent: v.recent.map(parseRecent), apps }
}

/** A short span, such as 14m, 3h or 2d. */
export function shortSpan(ms: number) {
  const minutes = Math.max(0, Math.round(ms / 60_000))
  if (minutes < 60) return `${minutes}m`
  if (minutes < 48 * 60) return `${Math.round(minutes / 60)}h`
  return `${Math.round(minutes / 1440)}d`
}

/** How long until a title leaves cooldown: days and hours, hours and minutes, or minutes. */
export function cooldownSpan(ms: number) {
  const minutes = Math.max(0, Math.floor(ms / 60_000))
  const days = Math.floor(minutes / 1440), hours = Math.floor((minutes % 1440) / 60), rest = minutes % 60
  if (days) return hours ? `${days}d ${hours}h` : `${days}d`
  if (hours) return rest ? `${hours}h ${rest}m` : `${hours}h`
  return `${rest}m`
}

/** How long ago, such as "14m ago". */
export const sinceText = (at: string, now: number) => Date.parse(at) > now - 60_000 ? 'just now' : `${shortSpan(now - Date.parse(at))} ago`

/** The line under the page title. */
export function overviewHeadline(v: Overview, now: number) {
  if (v.apps_total === 0) return 'No Arr apps yet.'
  if (v.apps_on === 0) return 'Keep searching is off on every app.'
  const head = v.apps_on === v.apps_total ? `All ${v.apps_total} ${v.apps_total === 1 ? 'app' : 'apps'} searching.` : `${v.apps_on} of ${v.apps_total} apps searching.`
  return v.last_search_at ? `${head} Last search ${sinceText(v.last_search_at, now)}.` : head
}

/** A count on a card; a dash before the first run. */
export const overviewCount = (n: number | null) => n === null ? '–' : n.toLocaleString('en-US')

const every = (minutes: number) => minutes % 1440 === 0 ? `${minutes / 1440}d` : minutes % 60 === 0 ? `${minutes / 60}h` : `${minutes}m`

/** The settings chips on an app's card. */
export function overviewChips(c: OverviewChipValues): { label: string; value: string; on?: boolean }[] {
  return [
    { label: 'Every', value: every(c.sleep_interval_mins) },
    { label: 'Batch', value: String(c.batch_size) },
    { label: 'Cap/h', value: c.hourly_cap ? String(c.hourly_cap) : 'none' },
    { label: 'Cooldown', value: `${c.cooldown_days}d` },
    { label: 'Grace', value: `${c.post_release_grace_hrs}h` },
    ...(c.upgrade_cooldown_days === null ? [] : [{ label: 'Upgrade', value: `${c.upgrade_cooldown_days}d`, on: true }]),
    ...(c.cutoff_enabled ? [{ label: 'Cutoff', value: 'on', on: true }] : []),
  ]
}

/** Eligible counts, in the green of the bar's eligible part. */
export const ELIGIBLE_TEXT = 'text-emerald-600 dark:text-emerald-400'

/** The hour's searches against the budget. */
export const overviewBudget = (app: Pick<OverviewApp, 'hourly_used' | 'hourly_cap'>) => app.hourly_cap ? `${app.hourly_used} / ${app.hourly_cap}` : `${app.hourly_used} this hour, no cap`

/** The card's footer: the next run, or why there is none, and the last search. */
export const overviewFooter = (app: OverviewApp, now: number) => ({
  next: app.running ? 'Searching now' : !app.enabled ? 'Off' : !app.app_enabled ? 'Paused while the app is off' : nextRunText(app.next_run_at, now),
  last: app.last_search_at ? `Last search ${sinceText(app.last_search_at, now)}` : 'No recent search',
})

/** The bar's parts in order, with their legend names. */
export const LIBRARY_PARTS = [
  { key: 'eligible', label: 'eligible' },
  { key: 'missing_cooldown', label: 'missing cooldown' },
  { key: 'cutoff_cooldown', label: 'cutoff cooldown' },
  { key: 'upgrade_cooldown', label: 'upgrade cooldown' },
  { key: 'unreleased', label: 'unreleased' },
] as const
