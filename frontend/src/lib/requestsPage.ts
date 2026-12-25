import type { RequestFilters, RequestMediaType } from './requests'
import { REVIEW_FILTERS, type ReviewFilter } from './requestReview'

/** The tabs on Requests, in order. */
const REQUESTS_TABS = ['pending', 'failed', 'all', 'mine', 'blocklist'] as const
export type RequestsTab = typeof REQUESTS_TABS[number]

export const REQUEST_TYPES: { id: RequestMediaType; label: string }[] = [
  { id: 'movie', label: 'Movies' }, { id: 'tv', label: 'Shows' }, { id: 'album', label: 'Albums' },
]

/** The longest search the server takes. */
export const REQUEST_SEARCH_MAX = 100

/** What Requests keeps in its address: the tab, its filters, and a status on All requests. */
export type RequestsQuery = RequestFilters & { tab?: RequestsTab; status?: Exclude<ReviewFilter, 'all'> }

/** The search as the server accepts it; undefined when there's nothing to search. */
export const requestSearchText = (input: string) => {
  const q = input.trim()
  return q === '' || [...q].length > REQUEST_SEARCH_MAX ? undefined : q
}

/** Reads the address's query, keeping only valid values that aren't the default. */
export const requestsSearch = (search: Record<string, unknown>): RequestsQuery => {
  const tab = REQUESTS_TABS.find((t) => t === search.tab)
  const status = REVIEW_FILTERS.find((s) => s === search.status)
  const type = REQUEST_TYPES.find((t) => t.id === search.type)?.id
  // A typed link may carry a title like 1917 as a number.
  const q = typeof search.q === 'string' || typeof search.q === 'number' ? requestSearchText(String(search.q)) : undefined
  return {
    ...(tab ? { tab } : {}), ...(tab === 'all' && status && status !== 'all' ? { status } : {}),
    ...(type ? { type } : {}), ...(search.sort === 'oldest' ? { sort: 'oldest' as const } : {}), ...(q ? { q } : {}),
  }
}

type RequestsAccess = { view: boolean; review: boolean; administrator: boolean }

/** The tabs someone sees. Failed shows while something has failed, or when a link asks for it. */
export const requestsTabs = ({ view, administrator }: RequestsAccess, failed: number, asked?: RequestsTab): RequestsTab[] =>
  REQUESTS_TABS.filter((tab) => tab === 'mine' || (tab === 'blocklist' ? administrator : view && (tab !== 'failed' || failed > 0 || asked === 'failed')))

/** The tab to show: the one asked for if it's there, otherwise Pending for people who decide and My requests for the rest. */
export const openRequestsTab = (asked: RequestsTab | undefined, tabs: RequestsTab[], { review }: RequestsAccess): RequestsTab =>
  asked && tabs.includes(asked) ? asked : review && tabs.includes('pending') ? 'pending' : 'mine'
