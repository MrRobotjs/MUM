import { parseOffsetTimestamp } from '../util/calendarDates'
import { parseKeepSearchingRun, type KeepSearchingPass, type KeepSearchingRun, type SearchedFrom } from './keepSearching'
import { parseStuckRemoval, parseStuckRun, stuckShownTitle, type StuckItem, type StuckRemoval, type StuckRun } from './stuckDownloads'

/** A title waiting before it's searched again. */
export type CooldownTitle = { title: string; pass: KeepSearchingPass; searched_at: string; ready_at: string }
/** A title that was searched for. */
export type SearchedTitle = { title: string; pass: SearchedFrom; searched_at: string }

/** One page of a list on an Arr app's page; total counts every page. */
export type HistoryPage<Item> = { items: Item[]; total: number; hasMore: boolean }

const PASSES = ['missing', 'cutoff', 'upgrade']
const stamp = (v: unknown) => typeof v === 'string' && v.length <= 64 && parseOffsetTimestamp(v) !== null
const title = (v: unknown) => typeof v === 'string' && v.length <= 300

export function parseCooldownTitle(value: unknown): CooldownTitle {
  const v = value as CooldownTitle
  if (!v || !title(v.title) || !PASSES.includes(v.pass) || !stamp(v.searched_at) || !stamp(v.ready_at)) throw Error('Invalid title in cooldown')
  return { title: v.title, pass: v.pass, searched_at: v.searched_at, ready_at: v.ready_at }
}

export function parseSearchedTitle(value: unknown): SearchedTitle {
  const v = value as SearchedTitle
  if (!v || !title(v.title) || !(PASSES.includes(v.pass) || v.pass === 'request') || !stamp(v.searched_at)) throw Error('Invalid searched title')
  return { title: v.title, pass: v.pass, searched_at: v.searched_at }
}

export function parseHistoryPage<Item>(value: unknown, parse: (item: unknown) => Item): HistoryPage<Item> {
  const v = value as { items: unknown[]; pagination: { page: number; total_items: number; total_pages: number } }
  const p = v?.pagination
  if (!Array.isArray(v?.items) || v.items.length > 100 || !p || ![p.page, p.total_items, p.total_pages].every((n) => Number.isSafeInteger(n) && n >= 0))
    throw Error('Invalid list')
  return { items: v.items.map(parse), total: p.total_items, hasMore: p.page < p.total_pages }
}

function parseRuns<Run>(value: unknown, parse: (run: unknown) => Run): Run[] {
  const runs = (value as { runs?: unknown })?.runs
  if (!Array.isArray(runs) || runs.length > 50) throw Error('Invalid list of runs')
  return runs.map(parse)
}

export const parseSearchRuns = (value: unknown): KeepSearchingRun[] => parseRuns(value, parseKeepSearchingRun)
export const parseStuckChecks = (value: unknown): StuckRun[] => parseRuns(value, parseStuckRun)
export const parseRemovalPage = (value: unknown): HistoryPage<StuckRemoval> => parseHistoryPage(value, parseStuckRemoval)

/** Items grouped by the day dayOf names for them, in their order. */
export function groupByDay<Item>(items: readonly Item[], dayOf: (item: Item) => string): { day: string; items: Item[] }[] {
  const groups: { day: string; items: Item[] }[] = []
  for (const item of items) {
    const day = dayOf(item)
    const last = groups[groups.length - 1]
    if (last?.day === day) last.items.push(item)
    else groups.push({ day, items: [item] })
  }
  return groups
}

/** A searched title split into its name and its season or episode: "MobLand" and "S02E03". */
export function splitEpisode(value: string): { name: string; detail: string } {
  const m = /^(.+) (S\d{1,3}(?:E\d{1,4})?)$/.exec(value)
  return m ? { name: m[1], detail: m[2] } : { name: value, detail: '' }
}

/** Downloads of one title with the same problem, shown on one row. */
export type AttentionGroup = { name: string; items: StuckItem[] }

/**
 * Downloads that need attention, those of one title on one row. The rows
 * closest to being removed come first; failed imports follow in their order.
 */
export function groupAttention(items: readonly StuckItem[]): AttentionGroup[] {
  const groups = new Map<string, AttentionGroup>()
  for (const item of [...items].sort((a, b) => Number(a.failed_import) - Number(b.failed_import) || b.strikes - a.strikes)) {
    const { name } = stuckShownTitle(item)
    const key = `${item.failed_import} ${name}`
    const group = groups.get(key)
    if (group) group.items.push(item)
    else groups.set(key, { name, items: [item] })
  }
  return [...groups.values()]
}

/** One line of an app's latest activity: a title searched for, or a download removed. */
export type ActivityEntry = { at: string; searched: SearchedTitle } | { at: string; removed: StuckRemoval }

/** The latest searches and removals together, newest first. */
export function latestActivity(searched: readonly SearchedTitle[], removed: readonly StuckRemoval[], limit: number): ActivityEntry[] {
  return [
    ...searched.map((s): ActivityEntry => ({ at: s.searched_at, searched: s })),
    ...removed.map((r): ActivityEntry => ({ at: r.occurred_at, removed: r })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)).slice(0, limit)
}

/** One line of the search history: a title searched for, or a run that couldn't search. */
export type SearchEntry = { at: string; searched: SearchedTitle } | { at: string; failed: KeepSearchingRun }

/**
 * The searches read so far with the runs that failed between them. While more
 * can be read, failures older than the last search wait for it.
 */
export function searchEntries(searched: readonly SearchedTitle[], runs: readonly KeepSearchingRun[], hasMore: boolean): SearchEntry[] {
  const oldest = hasMore && searched.length ? Date.parse(searched[searched.length - 1].searched_at) : -Infinity
  return [
    ...searched.map((s): SearchEntry => ({ at: s.searched_at, searched: s })),
    ...runs.filter((r) => r.code === 'failed' && Date.parse(r.finished_at) >= oldest).map((r): SearchEntry => ({ at: r.finished_at, failed: r })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
}
