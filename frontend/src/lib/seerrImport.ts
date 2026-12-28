import { requestJson } from '../util/apiClient'
import { displayCalendarDayDifference, formatDisplayTimestamp, formatInDisplayZone, type DisplayValues } from './accountDisplay'

// Importing requests, issues and blocked titles from Seerr, Overseerr or
// seerr-ng. MUM first reads them and says what importing would add; nothing is
// stored until the import is started. The API key is used once.

export const SEERR_IMPORT_PATH = '/api/admin-requests/seerr-import'

export type SeerrStep = 'connecting' | 'requests' | 'issues' | 'blocked_titles' | 'titles' | 'comparing' | 'importing'
export type SeerrProgress = Readonly<{ step: SeerrStep; done: number; total: number | null; seconds: number }>
export type SkippedPerson = Readonly<{ name: string; reason: 'plex' | 'jellyfin' | 'emby' | 'seerr_only'; requests: number; issues: number }>
type Counts<K extends string> = Readonly<Record<K, number>>
export type SeerrSummary = Readonly<{
  people: number
  skippedPeople: readonly SkippedPerson[]
  oldestRequest: string | null
  newestRequest: string | null
  requests: Counts<'found' | 'new' | 'already' | 'unlisted' | 'available' | 'approved' | 'pending' | 'declined' | 'failed'>
  issues: Counts<'found' | 'new' | 'already' | 'unlisted' | 'open' | 'fixed'>
  blockedTitles: Counts<'found' | 'new' | 'already' | 'unlisted'>
  leftOut: number
}>
export type SeerrLastImport = Readonly<{ state: 'completed' | 'failed' | 'stopped'; finishedAt: string; requests: number; issues: number; blockedTitles: number; peopleSkipped: number }>
export type SeerrImport = Readonly<{
  state: 'none' | 'reading' | 'ready' | 'failed' | 'importing'
  errorCode: string | null
  progress: SeerrProgress | null
  summary: SeerrSummary | null
  lastImport: SeerrLastImport | null
}>
export type SeerrChoice = Readonly<{ requests: boolean; issues: boolean; blockedTitles: boolean }>

const STEPS: readonly string[] = ['connecting', 'requests', 'issues', 'blocked_titles', 'titles', 'comparing', 'importing']
const STATES: readonly string[] = ['none', 'reading', 'ready', 'failed', 'importing']
const REASONS: readonly string[] = ['plex', 'jellyfin', 'emby', 'seerr_only']
const count = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0
const time = (v: unknown): v is string => typeof v === 'string' && Number.isFinite(Date.parse(v))

type Raw = Record<string, unknown>
const bad = (): never => { throw new Error('Invalid Seerr import') }

function counts<K extends string>(value: unknown, keys: readonly K[]): Counts<K> {
  const v = value as Raw | null
  if (!v || !keys.every(key => count(v[key]))) return bad()
  return Object.freeze(Object.fromEntries(keys.map(key => [key, v[key]]))) as Counts<K>
}

function parseSummary(value: unknown): SeerrSummary {
  const v = value as Raw
  const people = v.skipped_people
  if (!count(v.people) || !count(v.left_out) || !Array.isArray(people) || !(v.oldest_request === null || time(v.oldest_request)) || !(v.newest_request === null || time(v.newest_request))) return bad()
  return Object.freeze({
    people: v.people, leftOut: v.left_out, oldestRequest: v.oldest_request, newestRequest: v.newest_request,
    skippedPeople: people.map((p: Raw) => typeof p?.name === 'string' && p.name && REASONS.includes(p.reason as string) && count(p.requests) && count(p.issues)
      ? Object.freeze({ name: p.name, reason: p.reason, requests: p.requests, issues: p.issues }) as SkippedPerson : bad()),
    requests: counts(v.requests, ['found', 'new', 'already', 'unlisted', 'available', 'approved', 'pending', 'declined', 'failed']),
    issues: counts(v.issues, ['found', 'new', 'already', 'unlisted', 'open', 'fixed']),
    blockedTitles: counts(v.blocked_titles, ['found', 'new', 'already', 'unlisted']),
  })
}

export function parseSeerrImport(value: unknown): SeerrImport {
  const v = value as Raw | null
  if (!v || !STATES.includes(v.state as string) || !(v.error_code === null || typeof v.error_code === 'string') || (v.state === 'ready') !== Boolean(v.summary)
    || (v.state === 'reading' || v.state === 'importing') !== Boolean(v.progress)) return bad()
  const p = v.progress as Raw | null
  if (p && (!STEPS.includes(p.step as string) || !count(p.done) || !count(p.seconds) || !(p.total === null || count(p.total) && p.total >= p.done))) return bad()
  const last = v.last_import as Raw | null
  if (last && (!['completed', 'failed', 'stopped'].includes(last.state as string) || !time(last.finished_at) || ![last.requests, last.issues, last.blocked_titles, last.people_skipped].every(count))) return bad()
  return Object.freeze({
    state: v.state, errorCode: v.error_code,
    progress: p ? Object.freeze({ step: p.step, done: p.done, total: p.total, seconds: p.seconds }) : null,
    summary: v.summary ? parseSummary(v.summary) : null,
    lastImport: last ? Object.freeze({ state: last.state, finishedAt: last.finished_at, requests: last.requests, issues: last.issues, blockedTitles: last.blocked_titles, peopleSkipped: last.people_skipped }) : null,
  }) as SeerrImport
}

async function send(path = '', init: Parameters<typeof requestJson>[1] = {}): Promise<SeerrImport> {
  const { data } = await requestJson<{ data?: unknown }>(SEERR_IMPORT_PATH + path, init)
  return parseSeerrImport(data)
}

export const fetchSeerrImport = () => send()
export const checkSeerr = (address: string, apiKey: string) => send('/check', { method: 'POST', body: JSON.stringify({ address, api_key: apiKey }) })
/** Stops a check, or forgets what it read. */
export const discardSeerrCheck = () => send('', { method: 'DELETE' })
/** Imports what the check read. Sent once. */
export const startSeerrImport = (choice: SeerrChoice) => send('/start', { method: 'POST', body: JSON.stringify({ requests: choice.requests, issues: choice.issues, blocked_titles: choice.blockedTitles }) })

const failures: Record<string, string> = {
  seerr_unreachable: 'Seerr didn’t answer. Check the address, including the port, and that MUM can reach it.',
  key_refused: 'Seerr didn’t accept the API key. Copy it again from Seerr’s settings.',
  not_seerr: 'That address didn’t answer like Seerr. Check it, including the port.',
  too_large: 'This Seerr has more requests than MUM can import.',
  titles_unavailable: 'MUM couldn’t look up the titles. Check that TMDB is set up on the Integrations page, then try again.',
  timed_out: 'Reading from Seerr took too long.',
  shutdown: 'MUM stopped before the check finished.',
}
export const seerrFailure = (code: string | null) => failures[code ?? ''] ?? 'Seerr couldn’t be checked.'

const number = (n: number) => n.toLocaleString('en-US')
const many = (n: number, one: string, more = `${one}s`) => `${number(n)} ${n === 1 ? one : more}`
const list = (parts: string[]) => parts.length < 2 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`

const stepTitles: Record<SeerrStep, string> = {
  connecting: 'Connecting to Seerr', requests: 'Reading requests', issues: 'Reading issues', blocked_titles: 'Reading blocked titles',
  titles: 'Looking up the titles', comparing: 'Comparing with what MUM has', importing: 'Importing from Seerr',
}

/** What is going on in words, with the bar's percentage (null while it can't be known). */
export function seerrStep(p: SeerrProgress): { title: string; detail: string; percent: number | null } {
  return { title: stepTitles[p.step], detail: p.total ? `${number(p.done)} of ${number(p.total)}` : '', percent: p.total ? Math.floor(p.done / p.total * 100) : null }
}

/** "214 requests, 9 issues and 4 blocked titles". */
const things = (requests: number, issues: number, blocked: number) => list([many(requests, 'request'), many(issues, 'issue'), many(blocked, 'blocked title')])

export function seerrFound(s: SeerrSummary, display?: DisplayValues): string {
  const day = (value: string | null) => formatDisplayTimestamp(value, display, 'date', '')
  const from = day(s.oldestRequest), to = day(s.newestRequest)
  const span = !from ? '' : from === to ? `, from ${from}` : `, from ${from} to ${to}`
  return `Found ${things(s.requests.found, s.issues.found, s.blockedTitles.found)} in Seerr${span}.`
}

const sentence = (parts: string[]) => parts.length ? `${parts.join(', ')}.` : ''
const more = (already: number, where: string) => already ? `${number(already)} more ${already === 1 ? 'is' : 'are'} already ${where}.` : ''
const unlisted = (n: number) => n ? `${number(n)} ${n === 1 ? 'is' : 'are'} left out because TMDB no longer lists the title.` : ''

export type SeerrKind = Readonly<{ key: keyof SeerrChoice; title: string; new: number; detail: string }>

/** The three things that can be imported and what is in each. */
export function seerrKinds(s: SeerrSummary): SeerrKind[] {
  const { requests: r, issues: i, blockedTitles: b } = s
  const statuses = ([[r.available, 'available'], [r.approved, 'approved'], [r.pending, 'pending'], [r.declined, 'declined'], [r.failed, 'failed']] as const)
    .filter(([n]) => n).map(([n, word]) => `${number(n)} ${word}`)
  const issues = ([[i.open, 'open'], [i.fixed, 'fixed']] as const).filter(([n]) => n).map(([n, word]) => `${number(n)} ${word}`)
  const words = (...parts: string[]) => parts.filter(Boolean).join(' ')
  return [
    { key: 'requests', title: 'Requests', new: r.new, detail: words(sentence(statuses), more(r.already, 'in MUM'), unlisted(r.unlisted)) },
    { key: 'issues', title: 'Issues', new: i.new, detail: words(issues.length ? sentence([...issues, 'with their comments']) : '', more(i.already, 'in MUM'), unlisted(i.unlisted)) },
    { key: 'blockedTitles', title: 'Blocked titles', new: b.new, detail: words(more(b.already, 'blocked in MUM'), unlisted(b.unlisted)) },
  ]
}

const reasons: Record<SkippedPerson['reason'], string> = {
  plex: 'Plex account without a MUM account', jellyfin: 'Jellyfin account without a MUM account', emby: 'Emby account without a MUM account', seerr_only: 'Only has a Seerr login',
}
export const skippedReason = (p: SkippedPerson) => reasons[p.reason]
export const skippedCounts = (p: SkippedPerson) => [p.requests ? many(p.requests, 'request') : '', p.issues ? many(p.issues, 'issue') : ''].filter(Boolean).join(', ')

export const seerrMatched = (s: SeerrSummary) => `${number(s.people - s.skippedPeople.length)} of ${many(s.people, 'person', 'people')} matched`
export const nobodyMatches = (s: SeerrSummary) => s.people > 0 && s.skippedPeople.length === s.people
export const nobodyMatchesText = (s: SeerrSummary) =>
  `${s.people === 1 ? 'The one person in this Seerr doesn’t have' : `None of the ${number(s.people)} people in this Seerr have`} a linked account in MUM, so there ${s.blockedTitles.new ? 'are no requests or issues' : 'is nothing'} to import. Sync your media servers and link the accounts first.`

/** When and what the last import added, for the card. */
export function lastImportText(last: SeerrLastImport, display?: DisplayValues, now = new Date().toISOString()): string {
  const day = displayCalendarDayDifference(last.finishedAt, now, display)
  const at = formatInDisplayZone(last.finishedAt, display, { hour: 'numeric', minute: '2-digit', hourCycle: display?.time_format === '24' ? 'h23' : 'h12' }, '')
  const when = day === 0 ? ` today at ${at}` : day === -1 ? ` yesterday at ${at}` : day === null ? '' : ` ${formatDisplayTimestamp(last.finishedAt, display, 'date', '')}`
  const added = last.requests + last.issues + last.blockedTitles ? things(last.requests, last.issues, last.blockedTitles) : 'nothing new'
  const skipped = last.peopleSkipped ? ` ${many(last.peopleSkipped, 'person was', 'people were')} skipped.` : ''
  if (last.state !== 'completed') return `The last import${when} stopped early, after ${added}. Import again to add the rest.${skipped}`
  return `Last import${when}: ${added}.${skipped}`
}
