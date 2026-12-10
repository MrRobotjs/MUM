import { Link } from '@tanstack/react-router'
import { Poster } from '../library/LibraryOverview'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ISSUE_KINDS, ISSUE_STATUS, issueWhere, type Issue, type IssueStatus } from '../../lib/issues'
import { appLinks } from '../../router/appLinks'
import { cn } from '@/lib/utils'

/** An issue's status, coloured like the request status marks. */
const STATUS_PILLS: Record<IssueStatus, string> = {
  open: 'bg-yellow-500 ring-yellow-300',
  fixed: 'bg-green-500 ring-green-300',
  wont_fix: 'bg-red-500 ring-red-300',
}

export const IssueStatusPill = ({ status }: { status: IssueStatus }) => (
  <span className={cn('inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold text-white shadow-sm ring-1', STATUS_PILLS[status])}>
    {ISSUE_STATUS[status]}
  </span>
)

/** What the issue is about: its kind, and for a show which season and episode. */
export const IssueSubject = ({ issue }: { issue: Issue }) => {
  const where = issueWhere(issue)
  return <span>{ISSUE_KINDS[issue.kind]}{where ? ` · ${where}` : ''}</span>
}

/** One issue in a list; the whole card opens its thread. */
export const IssueCard = ({ issue, showReporter }: { issue: Issue; showReporter?: boolean }) => {
  const { formatRelative } = useAccountDisplay()
  const replies = issue.posts - 1
  return (
    <li>
      <Link {...appLinks.issue(issue.id)} className="flex flex-col gap-4 rounded-xl border bg-surface p-4 shadow-sm transition-colors hover:bg-muted/40 sm:flex-row sm:items-center">
        <div className="flex min-w-0 flex-1 items-center gap-4">
          <Poster url={issue.poster_url} title={issue.title} className="aspect-2/3 w-12 shrink-0 shadow-sm sm:w-16" />
          <div className="min-w-0 space-y-1">
            {issue.year ? <div className="text-xs font-medium text-muted-foreground">{issue.year}</div> : null}
            <div className="flex min-w-0 items-baseline gap-2">
              <span className="truncate text-lg font-bold" title={issue.title}>{issue.title}</span>
              <span className="shrink-0 text-sm text-muted-foreground">#{issue.id}</span>
            </div>
            <div className="text-sm text-muted-foreground"><IssueSubject issue={issue} /></div>
          </div>
        </div>
        <div className="min-w-0 space-y-1.5 text-sm sm:w-72">
          <div className="flex items-center gap-2"><span className="font-semibold text-muted-foreground">Status</span><IssueStatusPill status={issue.status} /></div>
          <div className="text-muted-foreground">
            Reported {formatRelative(issue.created_at)}{showReporter ? ` by ${issue.reporter}` : ''}
          </div>
          <div className="text-muted-foreground">{replies === 0 ? 'No replies yet' : `${replies} ${replies === 1 ? 'reply' : 'replies'} · last ${formatRelative(issue.last_post_at)}`}</div>
        </div>
      </Link>
    </li>
  )
}
