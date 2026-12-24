import { useEffect } from 'react'
import useSWR from 'swr'
import useSWRInfinite from 'swr/infinite'
import { parseCooldownTitle, parseHistoryPage, parseRemovalPage, parseSearchRuns, parseSearchedTitle, parseStuckChecks, type HistoryPage } from '../lib/arrAppHistory'
import type { KeepSearchingPass } from '../lib/keepSearching'
import { subscribeToChannel } from '../lib/realtimeSocket'
import { requestJson } from '../util/apiClient'

const REFRESH = 30_000

const read = async (url: string) => (await requestJson<{ data: unknown }>(url)).data

/** Runs refresh as soon as MUM finishes searching or checking. */
function useRefreshOnRun(refresh: () => unknown) {
  useEffect(() => subscribeToChannel('system.keep_searching', (event) => { if (event.type === 'KeepSearching') void refresh() }), [refresh])
}

/** A list read a page at a time; Show more reads the next. */
function usePages<Item>(path: string, size: number, parse: (value: unknown) => HistoryPage<Item>) {
  const { data, error, isLoading, isValidating, size: pages, setSize, mutate } = useSWRInfinite(
    (index: number, previous: HistoryPage<Item> | null) => previous && !previous.hasMore ? null : `${path}${path.includes('?') ? '&' : '?'}page=${index + 1}&page_size=${size}`,
    async (url: string) => parse(await read(url)),
    { refreshInterval: REFRESH, revalidateAll: true },
  )
  useRefreshOnRun(mutate)
  return {
    items: data?.flatMap((page) => page.items) ?? [],
    total: data?.[0]?.total ?? 0,
    hasMore: Boolean(data?.[data.length - 1]?.hasMore),
    loading: isLoading,
    loadingMore: isValidating && Boolean(data) && data!.length < pages,
    error,
    showMore: () => setSize((n) => n + 1),
  }
}

const cooldownPage = (value: unknown) => parseHistoryPage(value, parseCooldownTitle)
const searchedPage = (value: unknown) => parseHistoryPage(value, parseSearchedTitle)

/** The titles waiting before they can be searched again, soonest first. */
export const useCooldownTitles = (app: number, pass: KeepSearchingPass | 'all') =>
  usePages(`/api/arr-apps/${app}/keep-searching/cooldowns${pass === 'all' ? '' : `?pass=${pass}`}`, 10, cooldownPage)

/** What was searched for in the last 30 days, newest first. */
export const useSearchHistory = (app: number, size = 20) => usePages(`/api/arr-apps/${app}/keep-searching/history`, size, searchedPage)

/** What was removed in the last 30 days, or would have been in a dry run, newest first. */
export const useStuckRemovals = (app: number, size = 10) => usePages(`/api/arr-apps/${app}/stuck-downloads/removals`, size, parseRemovalPage)

/** The latest 50 search runs, with the ones that found nothing. */
export const useSearchRuns = (app: number) => {
  const { data, error, isLoading, mutate } = useSWR(`/api/arr-apps/${app}/keep-searching/runs`, async (url: string) => parseSearchRuns(await read(url)), { refreshInterval: REFRESH })
  useRefreshOnRun(mutate)
  return { runs: data ?? [], error, loading: isLoading }
}

/** The latest 50 checks for stuck downloads. */
export const useStuckChecks = (app: number) => {
  const { data, error, isLoading } = useSWR(`/api/arr-apps/${app}/stuck-downloads/runs`, async (url: string) => parseStuckChecks(await read(url)), { refreshInterval: REFRESH })
  return { checks: data ?? [], error, loading: isLoading }
}
