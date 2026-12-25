import { Link } from '@tanstack/react-router'
import { ISSUE_KINDS, issueTitle, type Issue } from '../../lib/issues'
import { useIssueWhere } from '../../hooks/useIssueWhere'
import { titleName } from '../../lib/requests'
import { IssueDetailsHistory } from './IssueDetailsHistory'
import { IssuePicture, IssueServerBadge, IssueStatusPill, PrivateMark } from './IssueCard'
import { appLinks } from '../../router/appLinks'
import { Badge } from '@/components/ui/badge'

export const IssueHeader = ({ issue, menu }: { issue: Issue; menu: React.ReactNode }) => {
  const picture = <IssuePicture issue={issue} className="aspect-2/3 w-16 shadow-sm sm:w-20" />
  const about = issueTitle(issue)
  const where = useIssueWhere(issue)
  const link = about ? appLinks.requestedTitle(about) : null
  return (
    <div className="flex items-start gap-4 border-b pb-5">
      {issue.title && issue.poster_url ? (link ? <Link {...link} className="shrink-0">{picture}</Link> : <div className="shrink-0">{picture}</div>) : null}
      <div className="min-w-0 flex-1 space-y-1.5">
        <h1 className="truncate text-xl font-bold" title={issue.subject}>{issue.subject}<span className="ml-2 text-base font-normal text-muted-foreground">#{issue.id}</span></h1>
        {link && issue.title ? <Link {...link} className="block truncate text-sm font-medium underline-offset-4 hover:underline">{titleName(issue)}</Link> : null}
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <IssueStatusPill status={issue.status} progress={issue.progress} duplicateOf={issue.duplicate_of} linkDuplicate />
          <Badge variant="outline">{ISSUE_KINDS[issue.kind]}</Badge>
          <IssueServerBadge issue={issue} />
          {issue.visibility === 'private' ? <PrivateMark /> : null}
        </div>
        {where ? <div className="text-sm text-muted-foreground">{where}</div> : null}
      </div>
      {menu || issue.has_details_edits ? (
        <div className="flex shrink-0 items-start gap-1">
          {issue.has_details_edits ? <IssueDetailsHistory key={issue.id} issue={issue} /> : null}
          {menu}
        </div>
      ) : null}
    </div>
  )
}
