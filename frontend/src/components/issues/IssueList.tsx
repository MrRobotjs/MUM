import { useIssueList } from '../../hooks/useIssues'
import type { IssueFilter } from '../../lib/issues'
import { IssueCard } from './IssueCard'
import { IssueRow } from './IssueRow'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

/** Issues matching filter, newest first. */
export const IssueList = ({ filter, empty, view = 'cards' }: { filter: IssueFilter; empty: string; view?: 'list' | 'cards' }) => {
  const { issues, error, loading, hasMore, loadMore } = useIssueList(filter)
  const compact = view === 'list'
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !issues) return <div role="status" className={cn('space-y-3', compact && 'px-5 py-4')}>
    <span className="sr-only">Loading issues</span>
    {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className={compact ? 'h-10 w-full' : 'h-28 w-full rounded-xl'} />)}
  </div>
  if (issues.length === 0) return <div className={cn('p-6 text-center text-sm text-muted-foreground', !compact && 'rounded-lg border bg-muted/20')}>{empty}</div>
  const Item = compact ? IssueRow : IssueCard
  return (
    <div className={cn(!compact && 'space-y-3')}>
      <ul className={compact ? 'divide-y divide-border' : 'space-y-3'}>{issues.map((issue) => <Item key={issue.id} issue={issue} />)}</ul>
      {hasMore ? <div className={cn('flex justify-center', compact && 'border-t p-3')}><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
    </div>
  )
}
