import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faCircleExclamation, faHand, faLock, faServer } from '@fortawesome/free-solid-svg-icons'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from './issueIcons'
import { Poster } from '../library/LibraryOverview'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshIssues } from '../../hooks/useIssues'
import { useIssueWhere } from '../../hooks/useIssueWhere'
import { useDiscoverDetails } from '../../hooks/useDiscover'
import { ISSUE_KINDS, issueStatusLabel, followIssue, meTooLine, unfollowIssue, type Issue, type IssueStatus, type IssueProgress } from '../../lib/issues'
import { IssueTimestamp } from './IssueTimestamp'
import { titleName } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Badge as TintBadge } from '../common/Badge'
import { ServiceIcon } from '../services/ServiceIcon'
import { getServicePalette } from '../../config/mediaServiceMetadata'
import { serverColorStyle } from '../../lib/serverColor'

/** An issue's status. */
const STATUS_PILLS: Record<IssueStatus, string> = {
  open: 'bg-[#1f883d] dark:bg-[#238636]',
  fixed: 'bg-[#8250df] dark:bg-[#8957e5]',
  not_planned: 'bg-[#59636e] dark:bg-[#656c76]',
  duplicate: 'bg-[#59636e] dark:bg-[#656c76]',
}

export const IssueStatusPill = ({ status, progress = 'backlog', duplicateOf = null, linkDuplicate = false }: { status: IssueStatus; progress?: IssueProgress; duplicateOf?: number | null; linkDuplicate?: boolean }) => (
  <span aria-label={status === 'fixed' ? 'Closed: fixed' : status === 'not_planned' ? 'Closed: not planned' : undefined} className={cn('inline-flex items-center justify-center gap-1 rounded-full border border-transparent px-2 py-0.5 text-xs font-semibold text-white', STATUS_PILLS[status])}>
    <FontAwesomeIcon icon={status === 'open' ? ISSUE_PROGRESS_ICONS[progress] : ISSUE_CLOSE_ICONS[status]} aria-hidden="true" />
    {status === 'duplicate' && duplicateOf !== null && linkDuplicate ? <span>Duplicate of <Link {...appLinks.issue(duplicateOf)} className="underline underline-offset-2 hover:no-underline">#{duplicateOf}</Link></span> : issueStatusLabel(status, progress, duplicateOf)}
  </span>
)

/** Marks a private issue: only its reporter and people who review issues see it. */
export const PrivateMark = () => (
  <span className="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-medium text-muted-foreground" title="Only the reporter and people who review issues can see this issue">
    <FontAwesomeIcon icon={faLock} className="size-3" />Private
  </span>
)

export const IssueServerBadge = ({ issue }: { issue: Issue }) => issue.server && issue.service_type
  ? <span style={serverColorStyle(issue.service_type, issue.server_color)} className="inline-flex"><TintBadge color={getServicePalette(issue.service_type).avatar} icon={<ServiceIcon serviceType={issue.service_type} />} maxLabelWidth="140px" hover={false}>{issue.server}</TintBadge></span>
  : null

/** What the issue is about: its kind, which season and episode of a show or track of an album, and the server it names. */
export const IssueAbout = ({ issue }: { issue: Issue }) => {
  const where = useIssueWhere(issue)
  return <span className="inline-flex flex-wrap items-center gap-1.5">
    <span>{[ISSUE_KINDS[issue.kind], where].filter(Boolean).join(' · ')}</span>
    <IssueServerBadge issue={issue} />
  </span>
}

/**
 * "Me too": someone with the same problem follows the issue, may reply in it
 * and hears when someone replies or changes it. Pressed again, they
 * stop following. Shows nothing to people who can't follow the issue.
 */
export const MeTooButton = ({ issue, size }: { issue: Issue; size?: 'sm' }) => {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const [busy, setBusy] = useState(false)
  if (!issue.can_follow && !issue.following) return null
  const toggle = async () => {
    setBusy(true)
    try {
      if (issue.following) {
        await unfollowIssue(issue.id)
        success('You won’t hear about this issue any more.')
      } else {
        await followIssue(issue.id)
        success('You’ll hear when someone replies or changes it, and you can reply in its thread.')
      }
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      setBusy(false)
    }
  }
  return (
    <Button type="button" size={size} variant={issue.following ? 'outline' : 'default'} disabled={busy} onClick={() => void toggle()}
      title={issue.following ? 'Stop following this issue' : 'I have this problem too'}>
      {busy ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={issue.following ? faCheck : faHand} />}
      {issue.following ? 'You have this too' : 'Me too'}
    </Button>
  )
}

/** The title's poster or square cover, or an icon for an issue without a title. */
export const IssuePicture = ({ issue, className }: { issue: Issue; className: string }) =>
  issue.title ? <Poster url={issue.poster_url} title={issue.title} className={cn(className, issue.media_type === 'album' && 'aspect-square')} />
    : (
      <div className={cn('flex items-center justify-center rounded-md bg-muted text-muted-foreground', className)} aria-hidden>
        <FontAwesomeIcon icon={issue.server ? faServer : faCircleExclamation} className="size-5" />
      </div>
    )

/** One issue in a list; the whole card opens its thread. */
export const IssueCard = ({ issue }: { issue: Issue }) => {
  const replies = issue.posts - 1
  const { details } = useDiscoverDetails(issue.media_type && issue.media_type !== 'album' && issue.tmdb_id ? { media_type: issue.media_type, tmdb_id: issue.tmdb_id } : null)
  return (
    <li>
      <Link {...appLinks.issue(issue.id)} className="relative isolate flex flex-col gap-4 overflow-hidden rounded-xl border bg-surface p-4 shadow-sm transition-colors hover:bg-muted/40 sm:flex-row sm:items-center">
        {details?.backdrop_url ? <div aria-hidden="true" className="pointer-events-none absolute inset-y-0 left-0 -z-10 w-full xl:w-2/3"><img src={details.backdrop_url} alt="" className="h-full w-full object-cover object-center" /><div className="absolute inset-0 bg-linear-to-r from-surface/45 to-surface" /></div> : null}
        <div className="flex min-w-0 flex-1 items-center gap-4">
          {issue.title && issue.poster_url ? <IssuePicture issue={issue} className="aspect-2/3 w-12 shrink-0 shadow-sm sm:w-16" /> : null}
          <div className="min-w-0 space-y-1">
            {issue.title ? <div className="truncate text-xs font-medium text-muted-foreground">{titleName(issue)}</div> : null}
            <div className="flex min-w-0 items-baseline gap-2">
              <span className="truncate text-lg font-bold" title={issue.subject}>{issue.subject}</span>
              <span className="shrink-0 text-sm text-muted-foreground">#{issue.id}</span>
            </div>
            <div className="text-sm text-muted-foreground"><IssueAbout issue={issue} /></div>
          </div>
        </div>
        <div className="min-w-0 space-y-1.5 text-sm sm:w-72">
          <div className="flex flex-wrap items-center gap-2"><span className="font-semibold text-muted-foreground">Status</span><IssueStatusPill status={issue.status} progress={issue.progress} duplicateOf={issue.duplicate_of} />{issue.visibility === 'private' ? <PrivateMark /> : null}</div>
          <div className="text-muted-foreground">
            Reported <IssueTimestamp value={issue.created_at} />{issue.mine ? '' : ` by ${issue.reporter}`}
          </div>
          <div className="text-muted-foreground">{replies === 0 ? 'No replies yet' : <>{replies} {replies === 1 ? 'reply' : 'replies'} · last <IssueTimestamp value={issue.last_post_at} /></>}</div>
          {meTooLine(issue.followers) ? <div className="text-muted-foreground">{meTooLine(issue.followers)}</div> : null}
        </div>
      </Link>
    </li>
  )
}
