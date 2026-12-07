import { useSWRConfig } from 'swr'
import useSWRInfinite from 'swr/infinite'
import { fetchRequestPage, myRequestsPath, type RequestPage } from '../lib/requests'

/** Your requests, newest first, a page at a time. */
export const useMyRequests = () => {
  const { data, error, isLoading, size, setSize, mutate } = useSWRInfinite(
    (index: number, previous: RequestPage | null) => (index === 0 ? myRequestsPath() : previous?.next_before ? myRequestsPath(previous.next_before) : null),
    fetchRequestPage, { revalidateOnFocus: false },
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

/** After a request changes: refresh the request lists, the pending count and the Discover titles that show request badges. */
export const useRefreshRequests = () => {
  const { mutate } = useSWRConfig()
  return () => mutate((key) => typeof key === 'string' && (key.startsWith('/api/discover/') || key.includes('/api/requests') || key.includes('/api/admin-requests')))
}
