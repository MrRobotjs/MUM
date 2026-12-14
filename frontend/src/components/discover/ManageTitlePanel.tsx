import { useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faGear, faPen, faRotateRight, faXmark } from '@fortawesome/free-solid-svg-icons'
import { AvatarName } from '../users/AccountAvatar'
import { IssueAbout, IssueStatusPill } from '../issues/IssueCard'
import { DownloadProgress, FourKBadge, RequestStatusPill } from './RequestCard'
import { useRequestDecisions, type RequestDecisions } from './RequestDecisions'
import { ViewRequestButton } from './ViewRequestButton'
import { useAuth } from '../../contexts/AuthContext'
import { useIssueList } from '../../hooks/useIssues'
import { useTitleRequests } from '../../hooks/useRequestReview'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { pendingRequests, requestedSeasons, titleDownloads, type ReviewRequest } from '../../lib/requestReview'
import type { Issue } from '../../lib/issues'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'

const Section = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className="space-y-2">
    <h3 className="text-sm font-semibold">{title}</h3>
    {children}
  </section>
)

/** One request in the panel: who asked and when, its status, and the decisions it allows. */
const ManagedRequest = ({ request, decisions }: { request: ReviewRequest; decisions: RequestDecisions }) => {
  const { formatRelative } = useAccountDisplay()
  const busy = decisions.busy(request)
  const seasons = requestedSeasons(request.seasons)
  return (
    <li className="space-y-2 rounded-lg border p-3 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <AvatarName key={request.requested_by.uuid} url={request.requested_by.avatar_url} name={request.requested_by.name} />
        <div className="flex items-center gap-1.5">{request.is_4k ? <FourKBadge /> : null}<RequestStatusPill status={request.status} /></div>
      </div>
      <div className="text-muted-foreground">{['Requested ' + formatRelative(request.created_at), seasons].filter(Boolean).join(' · ')}</div>
      {request.decline_reason ? <div className="text-muted-foreground">“{request.decline_reason}”</div> : null}
      {request.failure ? <div className="text-destructive">{request.failure}</div> : null}
      {request.status === 'pending' ? (
        <div className="flex gap-2">
          <Button size="icon" className="bg-green-600 text-white hover:bg-green-700" onClick={() => decisions.approve(request)} disabled={busy} aria-label="Approve" title="Approve"><FontAwesomeIcon icon={faCheck} /></Button>
          <Button size="icon" variant="outline" onClick={() => decisions.approveWithOptions(request)} disabled={busy} aria-label="Approve with options" title="Approve with options"><FontAwesomeIcon icon={faPen} /></Button>
          <Button size="icon" variant="destructive" onClick={() => decisions.decline(request)} disabled={busy} aria-label="Decline" title="Decline"><FontAwesomeIcon icon={faXmark} /></Button>
        </div>
      ) : request.status === 'failed' ? (
        <div className="flex gap-2">
          <Button size="sm" onClick={() => decisions.retry(request)} disabled={busy}><FontAwesomeIcon icon={faRotateRight} />Retry</Button>
          <Button size="sm" variant="destructive" onClick={() => decisions.decline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
        </div>
      ) : null}
    </li>
  )
}

/**
 * Manage movie / Manage series: for people who manage requests, every request
 * for the title with Approve, Approve with options, Decline and Retry; what
 * Radarr or Sonarr reports downloading for it; and its open issues.
 */
export const ManageTitlePanel = ({ title, requests, issues, decisions, open, onOpenChange }: {
  title: { media_type: 'movie' | 'tv'; title: string }
  requests: ReviewRequest[]
  issues: Issue[]
  decisions: RequestDecisions
  open: boolean
  onOpenChange: (open: boolean) => void
}) => {
  const downloads = titleDownloads(requests)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 overflow-y-auto sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{title.media_type === 'tv' ? 'Manage series' : 'Manage movie'}</SheetTitle>
          <SheetDescription>{title.title}</SheetDescription>
        </SheetHeader>
        <div className="space-y-6 px-4 pb-6">
          <Section title="Requests">
            {requests.length ? <ul className="space-y-2">{requests.map((r) => <ManagedRequest key={r.id} request={r} decisions={decisions} />)}</ul>
              : <p className="text-sm text-muted-foreground">No requests.</p>}
          </Section>
          {downloads.length ? (
            <Section title="Downloads">
              <ul className="space-y-3 text-sm">
                {downloads.map((r) => r.download ? (
                  <li key={r.id} className="space-y-1">
                    <div className="font-medium">{r.is_4k ? '4K' : 'Standard'}</div>
                    <DownloadProgress download={r.download} />
                  </li>
                ) : null)}
              </ul>
            </Section>
          ) : null}
          {issues.length ? (
            <Section title="Open issues">
              <ul className="space-y-2">
                {issues.map((issue) => (
                  <li key={issue.id}>
                    <Link {...appLinks.issue(issue.id)} className="block space-y-1 rounded-lg border p-3 text-sm hover:bg-muted/40">
                      <div className="flex items-center justify-between gap-2"><span className="truncate font-medium">{issue.subject}</span><IssueStatusPill status={issue.status} /></div>
                      <div className="text-muted-foreground"><IssueAbout issue={issue} /></div>
                    </Link>
                  </li>
                ))}
              </ul>
            </Section>
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}

/**
 * Place View Request before the title actions and the Manage cog after them
 * for people who can manage requests and have requests or open issues to review.
 */
export const ManageTitleButtons = ({ title, showsIssues, children }: {
  title: { media_type: 'movie' | 'tv'; tmdb_id: number; title: string }
  showsIssues: boolean
  children: ReactNode
}) => {
  const { canManageRequests } = useAuth()
  const requests = useTitleRequests(title, canManageRequests)
  const { issues } = useIssueList(canManageRequests && showsIssues ? { media_type: title.media_type, tmdb_id: title.tmdb_id, status: 'open' } : null)
  const decisions = useRequestDecisions()
  const [open, setOpen] = useState(false)
  const pending = pendingRequests(requests)
  const openIssues = issues ?? []
  if (!canManageRequests || (requests.length === 0 && openIssues.length === 0)) return <>{children}</>
  const what = title.media_type === 'tv' ? 'series' : 'movie'
  return (
    <>
      {pending.length ? <ViewRequestButton pending={pending} decisions={decisions} onView={() => setOpen(true)} /> : null}
      {children}
      <Button variant="outline" size="icon" onClick={() => setOpen(true)} aria-label={`Manage ${what}`} title={`Manage ${what}`}><FontAwesomeIcon icon={faGear} /></Button>
      <ManageTitlePanel title={title} requests={requests} issues={openIssues} decisions={decisions} open={open} onOpenChange={setOpen} />
      {decisions.dialogs}
    </>
  )
}
