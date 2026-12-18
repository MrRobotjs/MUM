import useSWR from 'swr'
import useSWRInfinite from 'swr/infinite'
import { readRequestData, useRequestCacheKey } from './useRequests'
import { REVIEW_SUMMARY_PATH, fetchReviewPage, fetchWaitingCount, reviewPath, titleReviewPath, type ReviewFilter, type ReviewPage, type ReviewRequest } from '../lib/requestReview'

/** Requests with one status (or all), newest first, a page at a time. */
export const useReviewRequests = (status: ReviewFilter) => {
  const key = useRequestCacheKey()
  const { data, error, isLoading, size, setSize, mutate } = useSWRInfinite(
    (index: number, previous: ReviewPage | null) => key(index === 0 ? reviewPath(status) : previous?.next_before ? reviewPath(status, previous.next_before) : null),
    readRequestData(fetchReviewPage), { revalidateOnFocus: true },
  )
  return {
    requests: data?.flatMap((page) => page.requests),
    error,
    loading: isLoading,
    hasMore: Boolean(data?.[data.length - 1]?.next_before),
    loadMore: () => setSize(size + 1),
    refresh: mutate,
  }
}

/** Pending requests and open issues for the sidebar badge, refreshed every minute. */
export const useWaitingRequestCount = (enabled: boolean) => {
  const key = useRequestCacheKey()
  const { data } = useSWR(key(enabled ? REVIEW_SUMMARY_PATH : null), readRequestData(fetchWaitingCount), { refreshInterval: 60_000 })
  return data ?? null
}

/** Every request for one title, newest first, for its Manage panel and View Request; nothing unless enabled. */
export const useTitleRequests = (title: { media_type: 'movie' | 'tv'; tmdb_id: number }, enabled: boolean): ReviewRequest[] => {
  const key = useRequestCacheKey()
  const { data } = useSWR(key(enabled ? titleReviewPath(title) : null), readRequestData(fetchReviewPage), { revalidateOnFocus: true })
  return data?.requests ?? []
}
