import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faComment } from '@fortawesome/free-regular-svg-icons'
import { ISSUE_KINDS, issueStatusLabel, type Issue } from '../../lib/issues'
import { useIssueWhere } from '../../hooks/useIssueWhere'
import { titleName } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { IssuePicture, PrivateMark } from './IssueCard'
import { IssueTimestamp } from './IssueTimestamp'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from './issueIcons'
import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

export function IssueRow({ issue, selection }: {
  issue: Issue
  selection?: { checked: boolean; disabled: boolean; toggle: (checked: boolean) => void }
}) {
  const open = issue.status === 'open'
  const status = issueStatusLabel(issue.status, issue.progress, issue.duplicate_of)
  const icon = open ? ISSUE_PROGRESS_ICONS[issue.progress] : ISSUE_CLOSE_ICONS[issue.status]
  const color = open ? 'text-status-success' : issue.status === 'fixed' ? 'text-purple-500' : 'text-muted-foreground'
  const replies = issue.posts - 1
  const where = useIssueWhere(issue)
  return (
    <li className={cn(selection && 'flex items-start', selection?.checked ? 'bg-primary/10 hover:bg-primary/15' : 'hover:bg-muted/40')}>
      {selection ? <Checkbox className="mt-4 ml-4 sm:ml-5"
        aria-label={`Select issue #${issue.id}`} checked={selection.checked} disabled={selection.disabled}
        onCheckedChange={checked => selection.toggle(checked === true)} /> : null}
      <Link {...appLinks.issue(issue.id)} className={cn('flex min-w-0 flex-1 items-start gap-3 px-4 py-3 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring sm:px-5', selection && 'pl-3 sm:pl-3')}>
        <span title={status} className={color}><FontAwesomeIcon icon={icon} /><span className="sr-only">{status}</span></span>
        {issue.title && issue.poster_url ? <IssuePicture issue={issue} className="aspect-2/3 w-7 shrink-0" /> : null}
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="min-w-0 wrap-anywhere font-semibold text-foreground">{issue.subject}</span>
            {issue.visibility === 'private' ? <PrivateMark /> : null}
          </div>
          <div className="mt-0.5 wrap-anywhere text-sm text-muted-foreground">
            #{issue.id} · {issue.reporter} opened <IssueTimestamp value={issue.created_at} /> · {ISSUE_KINDS[issue.kind]}
            {issue.title ? ` · ${titleName(issue)}` : null}{issue.track ? ` · ${where}` : null}
          </div>
        </div>
        {replies > 0 ? <span className="flex shrink-0 items-center gap-1 self-center text-sm text-muted-foreground" aria-label={`${replies} ${replies === 1 ? 'reply' : 'replies'}`}><FontAwesomeIcon icon={faComment} />{replies}</span> : null}
      </Link>
    </li>
  )
}
