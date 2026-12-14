import { useIssueList } from '../../hooks/useIssues'
import type { IssueFilter } from '../../lib/issues'
import { IssueCard } from './IssueCard'
import { IssueRow } from './IssueRow'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

/** Issues matching filter, newest first. */
export const IssueList = ({ filter, empty }: { filter: IssueFilter; empty: string }) =>
  <IssueResults result={useIssueList(filter)} empty={empty} />

type IssueSelection = { ids: ReadonlySet<number>; disabled: boolean; toggle: (id: number, checked: boolean) => void }

export const IssueResults = ({ result, empty, view = 'cards', selection }: {
  result: ReturnType<typeof useIssueList>
  empty: string
  view?: 'list' | 'cards'
  selection?: IssueSelection
}) => {
  const { issues, error, loading, hasMore, loadMore } = result
  const compact = view === 'list'
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !issues) return <div role="status" className={cn('space-y-3', compact && 'px-5 py-4')}>
    <span className="sr-only">Loading issues</span>
    {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className={compact ? 'h-10 w-full' : 'h-28 w-full rounded-xl'} />)}
  </div>
  if (issues.length === 0) return <div className={cn('p-6 text-center text-sm text-muted-foreground', !compact && 'rounded-lg border bg-muted/20')}>{empty}</div>
  return (
    <div className={cn(!compact && 'space-y-3')}>
      <ul className={compact ? 'divide-y divide-border' : 'space-y-3'}>
        {issues.map(issue => compact
          ? <IssueRow key={issue.id} issue={issue} selection={selection && {
              checked: selection.ids.has(issue.id), disabled: selection.disabled, toggle: checked => selection.toggle(issue.id, checked),
            }} />
          : <IssueCard key={issue.id} issue={issue} />)}
      </ul>
      {hasMore ? <div className={cn('flex justify-center', compact && 'border-t p-3')}><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
    </div>
  )
}
