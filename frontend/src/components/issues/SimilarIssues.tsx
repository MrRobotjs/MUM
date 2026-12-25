import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { Badge } from '@/components/ui/badge'
import { useSimilarIssues } from '../../hooks/useIssues'
import { useIssueWhere } from '../../hooks/useIssueWhere'
import { ISSUE_KINDS, meTooLine, similarIssuesPath, type Issue } from '../../lib/issues'
import { titleName, type TitleRef } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { IssuePicture, IssueServerBadge, IssueStatusPill, MeTooButton, PrivateMark } from './IssueCard'

/** How long typing pauses before the suggestions are looked up. */
const PAUSE_MS = 400

const IssueWhere = ({ issue }: { issue: Issue }) => {
  const where = useIssueWhere(issue)
  return where ? <span>{where}</span> : null
}

/**
 * "Is this already being discussed?": while someone writes a report, issues
 * they can read whose subject shares a word with theirs, or that are about the
 * same title, open ones first. Each opens in a new tab so the report isn't
 * lost, and "Me too" follows it instead of reporting it again.
 */
export const SimilarIssues = ({ subject, title }: { subject: string; title: TitleRef | null }) => {
  const [typed, setTyped] = useState(subject)
  useEffect(() => {
    const timer = setTimeout(() => setTyped(subject), PAUSE_MS)
    return () => clearTimeout(timer)
  }, [subject])
  const path = similarIssuesPath(typed, title)
  const { data } = useSimilarIssues(path)
  const issues = path ? data ?? [] : []
  if (issues.length === 0) return null
  return (
    <div className="space-y-3 rounded-lg border bg-muted/30 p-3">
      <div>
        <p className="text-sm font-semibold">Is this already being discussed?</p>
        <p className="text-xs text-muted-foreground">If one of these is your problem, say “Me too” to follow it instead of reporting it again.</p>
      </div>
      <ul className="space-y-2">
        {issues.map((issue) => (
          <li key={issue.id} className="flex flex-col gap-2 rounded-md bg-surface p-2 sm:flex-row sm:items-center">
            <div className="flex min-w-0 flex-1 items-center gap-3">
              <IssuePicture issue={issue} className="aspect-2/3 w-8 shrink-0" />
              <div className="min-w-0 space-y-0.5">
                <Link {...appLinks.issue(issue.id)} target="_blank" className="flex min-w-0 items-baseline gap-2 underline-offset-4 hover:underline">
                  <span className="truncate text-sm font-medium" title={issue.subject}>{issue.subject}</span>
                  <span className="shrink-0 text-xs text-muted-foreground">#{issue.id}</span>
                </Link>
                <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <IssueStatusPill status={issue.status} progress={issue.progress} duplicateOf={issue.duplicate_of} />
                  <Badge variant="outline">{ISSUE_KINDS[issue.kind]}</Badge>
                  {issue.visibility === 'private' ? <PrivateMark /> : <Badge variant="outline" className="text-muted-foreground">Public</Badge>}
                  {issue.title ? <span className="truncate">{titleName(issue)}</span> : null}
                  <IssueWhere issue={issue} />
                  <IssueServerBadge issue={issue} />
                  {meTooLine(issue.followers) ? <span>{meTooLine(issue.followers)}</span> : null}
                </div>
              </div>
            </div>
            <div className="shrink-0 sm:self-center"><MeTooButton issue={issue} size="sm" /></div>
          </li>
        ))}
      </ul>
    </div>
  )
}
