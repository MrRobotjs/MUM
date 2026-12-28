import { useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpRightFromSquare, faBan, faCheck, faGear, faInbox, faRotateRight, faSliders, faTrash, faXmark } from '@fortawesome/free-solid-svg-icons'
import { AccountAvatar } from '../users/AccountAvatar'
import { IssueAbout, IssueStatusPill } from '../issues/IssueCard'
import { BlockTitleDialog, useUnblockTitle } from './BlockTitleDialog'
import { DeleteRequestDialog } from './DeleteRequestDialog'
import { DownloadProgress, RequestedAgain } from './RequestRow'
import { FourKBadge, RequestStatusPill, SeasonChip } from './StatusBadges'
import { useRequestDecisions, type RequestDecisions } from './RequestDecisions'
import { useAuth } from '../../contexts/AuthContext'
import { useIssueList } from '../../hooks/useIssues'
import { useRequestArrPage, useTitleRequests } from '../../hooks/useRequestReview'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ARR_APPS, arrKindFor } from '../../lib/arrApps'
import type { DiscoverDetails } from '../../lib/discover'
import { requestSearchText } from '../../lib/requestsPage'
import { sentRequests, type ReviewRequest } from '../../lib/requestReview'
import { titleRef, type DescribedTitleRef } from '../../lib/requests'
import type { Issue } from '../../lib/issues'
import { appLinks, appPaths } from '../../router/appLinks'
import { ApiError } from '../../util/apiClient'
import { Button } from '@/components/ui/button'
import { SideDrawer } from '@/components/ui/side-drawer'
import { cn } from '@/lib/utils'

type ManagedTitle = DescribedTitleRef & { title: string; blocked: boolean }
/** A show's seasons, for which of the requested ones can be watched already. */
type ManagedSeasons = Pick<DiscoverDetails['seasons'][number], 'season_number' | 'available' | 'available_4k'>[]

const Section = ({ title, count, children }: { title: string; count?: number; children: ReactNode }) => (
  <section className="space-y-2.5">
    <h3 className="font-semibold">{title}{count && count > 1 ? <span className="ml-1.5 text-sm font-normal text-muted-foreground">{count}</span> : null}</h3>
    {children}
  </section>
)

/** What the panel calls each type. */
const MANAGED = { movie: 'movie', tv: 'show', album: 'album' }

const Detail = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="flex justify-between gap-4"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 text-right wrap-break-word">{children}</dd></div>
)

/** One request in the panel: who asked, how it stands, and the decisions it allows. */
const ManagedRequest = ({ request, seasons, decisions }: { request: ReviewRequest; seasons: ManagedSeasons; decisions: RequestDecisions }) => {
  const { formatRelative } = useAccountDisplay()
  const { hasPermission } = useAuth()
  const [deleting, setDeleting] = useState(false)
  const canReviewRequests = hasPermission('review_requests')
  const canDeleteRequests = hasPermission('delete_requests')
  const busy = decisions.busy(request)
  const { requested_by: requester, decided_by: decider, decided_at: decidedAt, searching } = request
  const pending = canReviewRequests && request.status === 'pending'
  const failed = canReviewRequests && request.status === 'failed'
  const available = (season: number) => seasons.some((s) => s.season_number === season && (request.is_4k ? s.available_4k : s.available))
  const details = [
    decider ? <Detail key="decided" label={request.status === 'declined' ? 'Declined by' : 'Approved by'}>{[decider.name, decidedAt && formatRelative(decidedAt)].filter(Boolean).join(' · ')}</Detail> : null,
    searching?.last_searched_at ? <Detail key="searched" label="Last searched">{`${formatRelative(searching.last_searched_at)} · ${searching.searches === 1 ? 'once' : `${searching.searches} times`}`}</Detail> : null,
    request.followers ? <Detail key="followers" label="Also want it">{request.followers === 1 ? '1 person' : `${request.followers} people`}</Detail> : null,
  ].filter((detail) => detail !== null)
  return (
    <li className="overflow-hidden rounded-xl border text-sm">
      <div className="space-y-3.5 p-4">
        <div className="flex items-center gap-3">
          <span className="shrink-0 [&_.account-avatar]:size-10! [&_.account-avatar]:text-sm!"><AccountAvatar key={requester.uuid} url={null} name={requester.name} /></span>
          <div className="min-w-0 flex-1">
            <div className="truncate text-base leading-snug font-semibold" title={requester.name}>{requester.name}</div>
            <div className="text-muted-foreground">Requested {formatRelative(request.created_at)}</div>
          </div>
          <div className="flex shrink-0 flex-wrap justify-end gap-1.5">{request.is_4k ? <FourKBadge /> : null}<RequestStatusPill request={request} /></div>
        </div>
        {request.failure ? <div className="text-destructive">{request.failure}</div> : null}
        <RequestedAgain request={request} />
        {request.decline_reason ? <div className="wrap-break-word text-muted-foreground">“{request.decline_reason}”</div> : null}
        {request.seasons.length ? (
          <div className="space-y-1.5">
            <div className="text-muted-foreground">Seasons</div>
            <ul className="flex flex-wrap gap-1.5">{request.seasons.map((n) => <li key={n}><SeasonChip season={n} available={available(n)} /></li>)}</ul>
          </div>
        ) : null}
        {request.download ? <DownloadProgress download={request.download} /> : null}
        {details.length ? <dl className="space-y-1.5">{details}</dl> : null}
      </div>
      {pending || failed || canDeleteRequests ? (
        <div className="space-y-2 border-t p-3">
          {pending || failed ? (
            <div className="flex gap-2">
              {pending ? <Button size="lg" className="flex-1" onClick={() => decisions.approve(request)} disabled={busy}><FontAwesomeIcon icon={faCheck} />Approve</Button>
                : request.requested_again ? null : <Button size="lg" className="flex-1" onClick={() => decisions.retry(request)} disabled={busy}><FontAwesomeIcon icon={faRotateRight} />Retry</Button>}
              <Button size="lg" variant="destructive" className="flex-1" onClick={() => decisions.decline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
            </div>
          ) : null}
          {pending || canDeleteRequests ? (
            <div className="flex flex-wrap gap-x-2 gap-y-1">
              {pending ? <Button variant="ghost" className="flex-auto gap-1.5 text-xs text-muted-foreground has-[>svg]:px-1 sm:text-sm" onClick={() => decisions.approveWithOptions(request)} disabled={busy}><FontAwesomeIcon icon={faSliders} />Approve with options</Button> : null}
              {canDeleteRequests ? <Button variant="ghost" className="flex-auto gap-1.5 text-xs text-muted-foreground has-[>svg]:px-1 sm:text-sm" onClick={() => setDeleting(true)} disabled={busy}><FontAwesomeIcon icon={faTrash} />Delete request</Button> : null}
            </div>
          ) : null}
        </div>
      ) : null}
      {deleting ? <DeleteRequestDialog request={request} close={() => setDeleting(false)} /> : null}
    </li>
  )
}

const OPTION = 'flex min-h-15 w-full items-center gap-3.5 px-4 py-2.5 text-left text-sm'
const PRESSABLE = 'transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:outline-none'

const OptionText = ({ icon, name, about, destructive }: { icon: IconDefinition; name: string; about: string; destructive?: boolean }) => (
  <>
    <FontAwesomeIcon icon={icon} fixedWidth className={destructive ? 'text-destructive' : 'text-muted-foreground'} />
    <span className="min-w-0 flex-1">
      <span className={cn('block font-medium', destructive && 'text-destructive')}>{name}</span>
      <span className="block text-muted-foreground">{about}</span>
    </span>
  </>
)

/** Opens a sent title in its Arr app, once the app has said where it is. Nothing is shown when it went to an app that is gone or turned off. */
const OpenInArrApp = ({ request }: { request: ReviewRequest }) => {
  const { page, error } = useRequestArrPage(request.id)
  const name = `Open in ${ARR_APPS[arrKindFor(request.media_type)].name}${request.is_4k ? ' (4K)' : ''}`
  if (error instanceof ApiError && error.status === 404) return null
  if (page?.url) {
    return (
      <li><a href={page.url} target="_blank" rel="noopener noreferrer" className={cn(OPTION, PRESSABLE)}>
        <OptionText icon={faArrowUpRightFromSquare} name={name} about={`See the ${MANAGED[request.media_type]} in ${page.app_name}, in a new tab`} />
      </a></li>
    )
  }
  const about = error ? error.message : page ? `${page.app_name} doesn’t have it any more` : 'Looking it up…'
  return <li className={cn(OPTION, 'opacity-60')}><OptionText icon={faArrowUpRightFromSquare} name={name} about={about} /></li>
}

/** What else can be done with the title itself. */
const TitleOptions = ({ title, requests }: { title: ManagedTitle; requests: ReviewRequest[] }) => {
  const { hasPermission } = useAuth()
  const canBlock = hasPermission('block_titles')
  const { unblock, unblocking } = useUnblockTitle()
  const [blocking, setBlocking] = useState(false)
  const what = MANAGED[title.media_type]
  if (!canBlock && requests.length === 0) return null
  return (
    <Section title="Options">
      <ul className="divide-y overflow-hidden rounded-xl border">
        {hasPermission('view_arr_apps') ? sentRequests(requests).map((r) => <OpenInArrApp key={r.id} request={r} />) : null}
        {requests.length ? (
          <li><Link to={appPaths.requests} search={{ tab: 'all', q: requestSearchText(title.title) }} className={cn(OPTION, PRESSABLE)}>
            <OptionText icon={faInbox} name="Show on the Requests page" about="See it with everyone’s requests" />
          </Link></li>
        ) : null}
        {canBlock ? (
          <li>
            {title.blocked ? (
              <button type="button" className={cn(OPTION, PRESSABLE)} disabled={unblocking} onClick={() => void unblock(title)}>
                <OptionText icon={faBan} name={`Unblock this ${what}`} about="People can request it again" />
              </button>
            ) : (
              <button type="button" className={cn(OPTION, PRESSABLE)} onClick={() => setBlocking(true)}>
                <OptionText icon={faBan} name={`Block this ${what}`} about="Nobody can request it until you unblock it" destructive />
              </button>
            )}
          </li>
        ) : null}
      </ul>
      {canBlock ? <BlockTitleDialog title={title} open={blocking} onOpenChange={setBlocking} /> : null}
    </Section>
  )
}

/**
 * Manage movie / show / album: for people who manage requests, every request
 * for the title with how far it is and the decisions it allows, its open
 * issues, and what else can be done with the title.
 */
export const ManageTitlePanel = ({ title, seasons = [], requests, issues, decisions, open, onOpenChange }: {
  title: ManagedTitle
  seasons?: ManagedSeasons
  requests: ReviewRequest[]
  issues: Issue[]
  decisions: RequestDecisions
  open: boolean
  onOpenChange: (open: boolean) => void
}) => {
  return (
    <SideDrawer open={open} onOpenChange={onOpenChange} icon={faGear} title={`Manage ${MANAGED[title.media_type]}`} description={title.title}>
      <div className="space-y-6">
        <Section title="Requests" count={requests.length}>
          {requests.length ? <ul className="space-y-3">{requests.map((r) => <ManagedRequest key={r.id} request={r} seasons={seasons} decisions={decisions} />)}</ul>
            : <p className="text-sm text-muted-foreground">No requests.</p>}
        </Section>
        {issues.length ? (
          <Section title="Open issues">
            <ul className="space-y-2">
              {issues.map((issue) => (
                <li key={issue.id}>
                  <Link {...appLinks.issue(issue.id)} className="block space-y-1 rounded-xl border p-4 text-sm hover:bg-muted/40">
                    <div className="flex items-center justify-between gap-2"><span className="truncate font-medium">{issue.subject}</span><IssueStatusPill status={issue.status} /></div>
                    <div className="text-muted-foreground"><IssueAbout issue={issue} /></div>
                  </Link>
                </li>
              ))}
            </ul>
          </Section>
        ) : null}
        <TitleOptions title={title} requests={requests} />
      </div>
    </SideDrawer>
  )
}

/**
 * Place the Manage cog after the title actions for people who can manage
 * requests and have requests or open issues to review; the panel it opens
 * holds the request decisions.
 */
export const ManageTitleButtons = ({ title, seasons, showsIssues, children }: {
  title: ManagedTitle
  /** A show's seasons. */
  seasons?: ManagedSeasons
  showsIssues: boolean
  children: ReactNode
}) => {
  const { hasPermission } = useAuth()
  const canReviewRequests = hasPermission('review_requests')
  const canManageRequests = canReviewRequests || hasPermission('delete_requests')
  const requests = useTitleRequests(title, canManageRequests)
  const { issues } = useIssueList(canReviewRequests && showsIssues ? { ...titleRef(title), status: 'open' } : null)
  const decisions = useRequestDecisions()
  const [open, setOpen] = useState(false)
  const openIssues = issues ?? []
  if (!canManageRequests || (requests.length === 0 && openIssues.length === 0)) return <>{children}</>
  const what = MANAGED[title.media_type]
  return (
    <>
      {children}
      <Button variant="outline" size="icon" onClick={() => setOpen(true)} aria-label={`Manage ${what}`} title={`Manage ${what}`}><FontAwesomeIcon icon={faGear} /></Button>
      <ManageTitlePanel title={title} seasons={seasons} requests={requests} issues={openIssues} decisions={decisions} open={open} onOpenChange={setOpen} />
      {canReviewRequests ? decisions.dialogs : null}
    </>
  )
}
