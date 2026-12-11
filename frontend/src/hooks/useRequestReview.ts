import useSWR from 'swr'
import useSWRInfinite from 'swr/infinite'
import { REVIEW_SUMMARY_PATH, fetchReviewPage, fetchWaitingCount, reviewPath, titleReviewPath, type ReviewFilter, type ReviewPage, type ReviewRequest } from '../lib/requestReview'

/** Requests for the admin Requests page with one status (or all), newest first, a page at a time. */
export const useReviewRequests = (status: ReviewFilter) => {
  const { data, error, isLoading, size, setSize } = useSWRInfinite(
    (index: number, previous: ReviewPage | null) => (index === 0 ? reviewPath(status) : previous?.next_before ? reviewPath(status, previous.next_before) : null),
    fetchReviewPage, { revalidateOnFocus: true },
  )
  return {
    requests: data?.flatMap((page) => page.requests),
    error,
    loading: isLoading,
    hasMore: Boolean(data?.[data.length - 1]?.next_before),
    loadMore: () => setSize(size + 1),
  }
}

/** Pending requests and open issues for the sidebar badge, refreshed every minute. */
export const useWaitingRequestCount = (enabled: boolean) => {
  const { data } = useSWR(enabled ? REVIEW_SUMMARY_PATH : null, fetchWaitingCount, { refreshInterval: 60_000 })
  return data ?? null
}

/** Every request for one title, newest first, for its Manage panel and View Request; nothing unless enabled. */
export const useTitleRequests = (title: { media_type: 'movie' | 'tv'; tmdb_id: number }, enabled: boolean): ReviewRequest[] => {
  const { data } = useSWR(enabled ? titleReviewPath(title) : null, fetchReviewPage, { revalidateOnFocus: true })
  return data?.requests ?? []
}
