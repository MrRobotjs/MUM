import useSWR, { useSWRConfig } from 'swr'
import useSWRInfinite from 'swr/infinite'
import {
  ISSUE_SERVERS_PATH, ISSUE_SUMMARY_PATH, fetchIssuePage, fetchIssueServers, fetchIssueThread, fetchOpenIssueCount, fetchSimilarIssues, issuePath, issuesPath,
  type IssueFilter, type IssuePage,
} from '../lib/issues'

/** Issues matching filter, newest first, a page at a time; nothing while filter is null. */
export const useIssueList = (filter: IssueFilter | null) => {
  const { data, error, isLoading, size, setSize } = useSWRInfinite(
    (index: number, previous: IssuePage | null) => (filter === null ? null : index === 0 ? issuesPath(filter) : previous?.next_before ? issuesPath({ ...filter, before: previous.next_before }) : null),
    fetchIssuePage, { revalidateOnFocus: false },
  )
  return {
    issues: data?.flatMap((page) => page.issues),
    error,
    loading: isLoading,
    hasMore: Boolean(data?.[data.length - 1]?.next_before),
    loadMore: () => setSize(size + 1),
  }
}

/** One issue and its thread. */
export const useIssueThread = (issue: number | null) => useSWR(issue ? issuePath(issue) : null, fetchIssueThread)

/** Issues like the one being reported, from similarIssuesPath; the last answer stays while the next loads. */
export const useSimilarIssues = (path: string | null) =>
  useSWR(path, fetchSimilarIssues, { revalidateOnFocus: false, keepPreviousData: true })

/** The servers the person may name on an issue. */
export const useIssueServers = () => useSWR(ISSUE_SERVERS_PATH, fetchIssueServers, { revalidateOnFocus: false })

/** Open issues, for administrators' sidebar badge. */
export const useOpenIssueCount = (enabled: boolean) => {
  const { data } = useSWR(enabled ? ISSUE_SUMMARY_PATH : null, fetchOpenIssueCount, { refreshInterval: 60_000 })
  return data ?? 0
}

/** After an issue changes: refresh every issue list and thread. */
export const useRefreshIssues = () => {
  const { mutate } = useSWRConfig()
  return () => mutate((key) => typeof key === 'string' && key.includes('/api/issues'))
}
