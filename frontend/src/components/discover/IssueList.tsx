import { useIssueList } from '../../hooks/useIssues'
import type { IssueFilter } from '../../lib/issues'
import { IssueCard } from './IssueCard'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** Issues matching filter, newest first; administrators' lists name the reporter. */
export const IssueList = ({ filter, empty, showReporter }: { filter: IssueFilter; empty: string; showReporter?: boolean }) => {
  const { issues, error, loading, hasMore, loadMore } = useIssueList(filter)
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !issues) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  if (issues.length === 0) return <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{empty}</div>
  return (
    <div className="space-y-3">
      <ul className="space-y-3">{issues.map((issue) => <IssueCard key={issue.id} issue={issue} showReporter={showReporter} />)}</ul>
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
    </div>
  )
}
