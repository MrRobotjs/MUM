import useSWR from 'swr'
import useSWRInfinite from 'swr/infinite'
import { readRequestData, useRequestCacheKey } from './useRequests'
import { REVIEW_SUMMARY_PATH, fetchRequestArrPage, fetchReviewPage, fetchRequestCounts, requestArrPagePath, reviewPath, titleReviewPath, type ReviewFilter, type ReviewPage, type ReviewRequest } from '../lib/requestReview'
import type { RequestFilters, TitleRef } from '../lib/requests'

/** Requests with one status (or all), searched, filtered and sorted, a page at a time. */
export const useReviewRequests = (status: ReviewFilter, filters: RequestFilters) => {
  const key = useRequestCacheKey()
  const { data, error, isLoading, size, setSize, mutate } = useSWRInfinite(
    (index: number, previous: ReviewPage | null) => key(index === 0 ? reviewPath(status, filters) : previous?.next_before ? reviewPath(status, filters, previous.next_before) : null),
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

/** How many requests are pending and how many failed, refreshed every minute. */
export const useRequestCounts = (enabled: boolean) => {
  const key = useRequestCacheKey()
  const { data } = useSWR(key(enabled ? REVIEW_SUMMARY_PATH : null), readRequestData(fetchRequestCounts), { refreshInterval: 60_000 })
  return data ?? null
}

/** Every request for one title, newest first, for its Manage panel; nothing unless enabled. */
export const useTitleRequests = (title: TitleRef, enabled: boolean): ReviewRequest[] => {
  const key = useRequestCacheKey()
  const { data } = useSWR(key(enabled ? titleReviewPath(title) : null), readRequestData(fetchReviewPage), { revalidateOnFocus: true })
  return data?.requests ?? []
}

/** A sent request's page in its Arr app. The app is asked, so an answer can take a moment. */
export const useRequestArrPage = (id: number) => {
  const key = useRequestCacheKey()
  const { data, error } = useSWR(key(requestArrPagePath(id)), readRequestData(fetchRequestArrPage), { revalidateOnFocus: false, shouldRetryOnError: false })
  return { page: data, error: error as Error | undefined }
}
