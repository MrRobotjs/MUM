import { useSyncExternalStore } from 'react'
import { useSWRConfig } from 'swr'
import useSWRInfinite from 'swr/infinite'
import { useAuth } from '../contexts/AuthContext'
import { getAuthSnapshot, subscribeToAuthStore } from '../store/authStore'
import { fetchRequestPage, myRequestsPath, type RequestFilters, type RequestPage } from '../lib/requests'

type RequestCacheKey = readonly [path: string, actor: string, generation: number, view: boolean, review: boolean, deleteRequests: boolean, removeMedia: boolean, administrator: boolean]

export function useRequestCacheKey() {
  const { user, hasPermission, isAdministrator } = useAuth()
  const auth = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot)
  return (path: string | null): RequestCacheKey | null => path && user && auth.status === 'authenticated'
    ? [path, user.uuid, auth.generation, hasPermission('view_requests'), hasPermission('review_requests'),
      hasPermission('delete_requests'), hasPermission('remove_requested_media'), isAdministrator]
    : null
}

export function readRequestData<Result>(read: (path: string) => Promise<Result>) {
  return async ([path, , generation]: RequestCacheKey) => {
    if (getAuthSnapshot().generation !== generation) throw Error('Sign-in changed')
    const result = await read(path)
    if (getAuthSnapshot().generation !== generation) throw Error('Sign-in changed')
    return result
  }
}

/** Your requests, searched, filtered and sorted, a page at a time. */
export const useMyRequests = (filters: RequestFilters) => {
  const key = useRequestCacheKey()
  const { data, error, isLoading, size, setSize, mutate } = useSWRInfinite(
    (index: number, previous: RequestPage | null) => key(index === 0 ? myRequestsPath(filters) : previous?.next_before ? myRequestsPath(filters, previous.next_before) : null),
    readRequestData(fetchRequestPage), { revalidateOnFocus: false },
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
  const { user } = useAuth()
  const generation = getAuthSnapshot().generation
  return () => mutate((key) => {
    if (!user || generation !== getAuthSnapshot().generation) return false
    if (Array.isArray(key)) {
      return key[1] === user.uuid && key[2] === generation && typeof key[0] === 'string' &&
        (key[0].startsWith('/api/requests') || key[0].startsWith('/api/admin-requests'))
    }
    return typeof key === 'string' && (key.startsWith('/api/discover/') || key.includes('/api/requests') || key.includes('/api/admin-requests'))
  })
}
