import { useSyncExternalStore } from 'react'
import useSWR, { useSWRConfig } from 'swr'
import useSWRInfinite from 'swr/infinite'
import { useAuth } from '../contexts/AuthContext'
import { getAuthSnapshot, subscribeToAuthStore } from '../store/authStore'
import {
  ISSUE_SERVERS_PATH, ISSUE_SUMMARY_PATH, fetchIssueCounts, fetchIssuePage, fetchIssuePostEdits, fetchIssuePostRevision, fetchIssueServers, fetchIssueThread, fetchOpenIssueCount, fetchSimilarIssues, issueCountsPath, issuePath, issuesPath,
  fetchIssueDetailsEdits, type IssueDetailsEdits, type IssueFilter, type IssuePage, type IssuePostEdits,
} from '../lib/issues'

type IssueCacheKey = readonly [path: string, actor: string, generation: number, view: boolean, report: boolean, review: boolean, remove: boolean, reveal: boolean]

function useIssueCacheKey() {
  const { user, hasPermission } = useAuth()
  const auth = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot)
  return (path: string | null): IssueCacheKey | null => path && user && auth.status === 'authenticated'
    ? [path, user.uuid, auth.generation, hasPermission('view_issues'), hasPermission('report_issues'), hasPermission('review_issues'), hasPermission('delete_issues'), hasPermission('reveal_anonymous_reporters')]
    : null
}

function readIssueData<Result>(read: (path: string) => Promise<Result>) {
  return async ([path, , generation]: IssueCacheKey) => {
    if (getAuthSnapshot().generation !== generation) throw Error('Sign-in changed')
    const result = await read(path)
    if (getAuthSnapshot().generation !== generation) throw Error('Sign-in changed')
    return result
  }
}

/** Issues matching filter, newest first, a page at a time. */
export const useIssueList = (filter: IssueFilter | null) => {
  const key = useIssueCacheKey()
  const { data, error, isLoading, size, setSize, mutate } = useSWRInfinite(
    (index: number, previous: IssuePage | null) => key(filter === null ? null : index === 0 ? issuesPath(filter) : previous?.next_before ? issuesPath({ ...filter, before: previous.next_before }) : null),
    readIssueData(fetchIssuePage),
  )
  return {
    issues: error ? undefined : data?.flatMap((page) => page.issues),
    error,
    loading: isLoading,
    hasMore: Boolean(data?.[data.length - 1]?.next_before),
    loadMore: () => setSize(size + 1),
    refresh: mutate,
  }
}

export const useIssueCounts = (search: string) => {
  const key = useIssueCacheKey()
  return useSWR(key(issueCountsPath(search)), readIssueData(fetchIssueCounts), { keepPreviousData: true })
}

/** One issue and its thread. */
export const useIssueThread = (issue: number | null) => {
  const key = useIssueCacheKey()
  return useSWR(key(issue ? issuePath(issue) : null), readIssueData(fetchIssueThread))
}

export const useIssuePostEdits = (issue: number, post: number, revision: number) => {
  const key = useIssueCacheKey()
  const path = `${issuePath(issue)}/posts/${post}/edits`
  const { data, error, isValidating, setSize } = useSWRInfinite(
    (index: number, previous: IssuePostEdits | null) => key(index === 0 ? `${path}?before=${revision + 1}` : previous?.next_before ? `${path}?before=${previous.next_before}` : null),
    readIssueData(fetchIssuePostEdits),
  )
  return {
    edits: error ? [] : data?.flatMap(page => page.edits) ?? [],
    error,
    isValidating,
    hasMore: Boolean(data?.[data.length - 1]?.next_before),
    loadMore: () => setSize(size => size + 1),
  }
}

export const useIssuePostRevision = (issue: number, post: number, revision: number) => {
  const key = useIssueCacheKey()
  return useSWR(key(`${issuePath(issue)}/posts/${post}/edits/${revision}`), readIssueData(fetchIssuePostRevision))
}

export const useIssueDetailsEdits = (issue: number, revision: number, open: boolean) => {
  const key = useIssueCacheKey()
  const path = `${issuePath(issue)}/edits`
  const { data, error, isValidating, setSize } = useSWRInfinite(
    (index: number, previous: IssueDetailsEdits | null) => key(!open ? null : index === 0 ? `${path}?before=${revision + 1}` : previous?.next_before ? `${path}?before=${previous.next_before}` : null),
    readIssueData(fetchIssueDetailsEdits),
  )
  return {
    edits: error ? [] : data?.flatMap(page => page.edits) ?? [],
    error,
    isValidating,
    hasMore: Boolean(data?.[data.length - 1]?.next_before),
    loadMore: () => setSize(size => size + 1),
  }
}

/** Issues like the one being reported. */
export const useSimilarIssues = (path: string | null) => {
  const key = useIssueCacheKey()
  return useSWR(key(path), readIssueData(fetchSimilarIssues))
}

/** The servers the person may name on an issue. */
export const useIssueServers = () => {
  const key = useIssueCacheKey()
  return useSWR(key(ISSUE_SERVERS_PATH), readIssueData(fetchIssueServers), { revalidateOnFocus: false })
}

/** Open issues, for the sidebar badge of Review Issues holders. */
export const useOpenIssueCount = (enabled: boolean) => {
  const key = useIssueCacheKey()
  const { data } = useSWR(key(enabled ? ISSUE_SUMMARY_PATH : null), readIssueData(fetchOpenIssueCount), { refreshInterval: 60_000 })
  return data ?? 0
}

/** After an issue changes, refresh cached issue data for the current login. */
export const useRefreshIssues = () => {
  const { mutate } = useSWRConfig()
  return () => mutate((key) => Array.isArray(key) && typeof key[0] === 'string' && key[0].startsWith('/api/issues') && key[2] === getAuthSnapshot().generation)
}
