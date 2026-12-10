import useSWR, { useSWRConfig } from 'swr'
import useSWRInfinite from 'swr/infinite'
import { fetchIssuePage, fetchIssueThread, issuePath, issuesPath, type IssueFilter, type IssuePage } from '../lib/issues'

/** Issues matching filter, newest first, a page at a time. */
export const useIssueList = (filter: IssueFilter) => {
  const { data, error, isLoading, size, setSize } = useSWRInfinite(
    (index: number, previous: IssuePage | null) => (index === 0 ? issuesPath(filter) : previous?.next_before ? issuesPath({ ...filter, before: previous.next_before }) : null),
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

/** After an issue changes: refresh every issue list and thread. */
export const useRefreshIssues = () => {
  const { mutate } = useSWRConfig()
  return () => mutate((key) => typeof key === 'string' && key.includes('/api/issues'))
}
