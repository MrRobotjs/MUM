/** Whether titles are out already; their release date decides, not where they can be watched. */
export const RELEASE_STATUSES = [{ id: 'out', label: 'Out now' }, { id: 'upcoming', label: 'Upcoming' }] as const
export type ReleaseStatus = typeof RELEASE_STATUSES[number]['id']

/** Dates are calendar days written YYYY-MM-DD, so they compare as text. */
export type DateSpan = { from?: string; to?: string }
export type ReleaseDates = DateSpan & { release?: ReleaseStatus }

const isoDay = (day: Date) => `${String(day.getFullYear()).padStart(4, '0')}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`
/** The viewer's calendar day, so many days from now. */
export const localDay = (after = 0, now = new Date()) => isoDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() + after))

/** The dates to ask for: Out now ends today at the latest and Upcoming starts tomorrow at the earliest. */
export function releaseSpan({ from, to, release }: ReleaseDates, now = new Date()): DateSpan {
  const today = localDay(0, now), tomorrow = localDay(1, now)
  if (release === 'out') return { from, to: to && to < today ? to : today }
  if (release === 'upcoming') return { from: from && from > tomorrow ? from : tomorrow, to }
  return { from, to }
}

/** Dates picked back to front are turned around, and a status that leaves no day is taken off. */
export function tidyRelease(dates: ReleaseDates, now = new Date()): ReleaseDates {
  const turned = dates.from && dates.to && dates.from > dates.to
  const { from, to } = turned ? { from: dates.to, to: dates.from } : dates
  const span = releaseSpan({ from, to, release: dates.release }, now)
  return { from, to, release: span.from && span.to && span.from > span.to ? undefined : dates.release }
}

/** Out now or Upcoming; picked dates it leaves nothing of are cleared. */
export function pickRelease(dates: ReleaseDates, release: ReleaseStatus | undefined, now = new Date()): ReleaseDates {
  const kept = tidyRelease({ ...dates, release }, now)
  return release && !kept.release ? { release } : kept
}

/** The decades to pick from, this one first, and everything before 1950. */
export const releaseDecades = (year = new Date().getFullYear()): (DateSpan & { label: string })[] => {
  const decades: (DateSpan & { label: string })[] = []
  for (let start = Math.floor(year / 10) * 10; start >= 1950; start -= 10) decades.push({ label: `${start}s`, from: `${start}-01-01`, to: `${start + 9}-12-31` })
  return [...decades, { label: 'Older', to: '1949-12-31' }]
}

/** Which decades the dates cover from end to end. */
export const decadesOn = ({ from, to }: DateSpan, decades: DateSpan[]) =>
  decades.map((d) => Boolean(from || to) && (from ?? '') <= (d.from ?? '') && (to ?? '9999') >= (d.to ?? '9999'))

/**
 * A decade fills in the dates. A second one covers everything between the
 * two, one of several picked is kept alone, and the only one is taken off.
 */
export function pickDecade(dates: ReleaseDates, decades: DateSpan[], picked: number): ReleaseDates {
  const on = decadesOn(dates, decades)
  const { from, to } = decades[picked]
  if (on[picked]) return { release: dates.release, ...(on.filter(Boolean).length > 1 ? { from, to } : {}) }
  const all = on.flatMap((v, i) => (v || i === picked ? [i] : []))
  const next = { from: decades[Math.max(...all)].from, to: decades[Math.min(...all)].to }
  // A decade that is over has nothing upcoming.
  return tidyRelease({ ...next, release: dates.release })
}

/** "2010–2029", "From 2010", "Up to 1949" for the picked dates; empty without any. */
export function describeDates({ from, to }: DateSpan) {
  const first = from?.slice(0, 4), last = to?.slice(0, 4)
  if (first && last) return first === last ? first : `${first}–${last}`
  return first ? `From ${first}` : last ? `Up to ${last}` : ''
}
