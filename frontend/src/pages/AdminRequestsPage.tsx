import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faXmark } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ConfirmAction } from '../components/users/AccountSettings'
import { AvatarName } from '../components/users/AccountAvatar'
import { Poster } from '../components/library/LibraryOverview'
import { useAlerts } from '../contexts/AlertContext'
import { useAccountDisplay } from '../hooks/useAccountDisplay'
import { useRefreshRequests } from '../hooks/useRequests'
import { useReviewRequests } from '../hooks/useRequestReview'
import { MEDIA_TYPE_LABELS } from '../lib/discover'
import { REQUEST_STATUS_LABELS, describeRequestedSeasons } from '../lib/requests'
import { DECLINE_REASON_LIMIT, REVIEW_FILTERS, approveRequest, declineReason, declineRequest, type ReviewFilter, type ReviewRequest } from '../lib/requestReview'
import { appLinks } from '../router/appLinks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'

const FILTER_LABELS: Record<ReviewFilter, string> = { all: 'All statuses', ...REQUEST_STATUS_LABELS }

/** One request: what was asked for, by whom and when, with Approve and Decline while it's pending. */
const ReviewItem = ({ request, onDecline }: { request: ReviewRequest; onDecline: (request: ReviewRequest) => void }) => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const { formatRelative } = useAccountDisplay()
  const [busy, setBusy] = useState(false)
  const seasons = request.media_type === 'tv' ? describeRequestedSeasons(request.seasons) : null

  const approve = async () => {
    setBusy(true)
    try {
      await approveRequest(request)
      success(`${request.title} approved.`)
      await refresh()
    } catch (e) {
      error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <li className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center">
      <div className="flex min-w-0 flex-1 gap-3">
        <Link {...appLinks.discoverTitle(request)} className="shrink-0">
          <Poster url={request.poster_url} title={request.title} className="aspect-2/3 w-12" />
        </Link>
        <div className="min-w-0 flex-1 space-y-1">
          <Link {...appLinks.discoverTitle(request)} className="block truncate text-sm font-medium hover:underline" title={request.title}>
            {request.title}{request.year ? ` (${request.year})` : ''}
          </Link>
          <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
            <Badge variant={request.status === 'pending' ? 'default' : 'secondary'}>{REQUEST_STATUS_LABELS[request.status]}</Badge>
            <span>{MEDIA_TYPE_LABELS[request.media_type]}{seasons ? ` · ${seasons}` : ''}</span>
            {request.followers ? <span>{request.followers === 1 ? '1 more person wants it' : `${request.followers} more people want it`}</span> : null}
          </div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1">
              <AvatarName key={request.requested_by.uuid} url={request.requested_by.avatar_url} name={request.requested_by.name} />
              <span>asked {formatRelative(request.created_at)}</span>
            </span>
            {request.decided_by && request.decided_at ? (
              <span>{request.status === 'declined' ? 'Declined' : 'Approved'} by {request.decided_by.name} {formatRelative(request.decided_at)}</span>
            ) : null}
          </div>
          {request.decline_reason ? <p className="text-xs text-muted-foreground">“{request.decline_reason}”</p> : null}
        </div>
      </div>
      {request.status === 'pending' ? (
        <div className="flex gap-2 sm:shrink-0">
          <Button variant="outline" size="sm" className="flex-1 sm:flex-none" onClick={() => onDecline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
          <Button size="sm" className="flex-1 sm:flex-none" onClick={approve} disabled={busy}><FontAwesomeIcon icon={faCheck} />Approve</Button>
        </div>
      ) : null}
    </li>
  )
}

/** Requests with one status, with Show more and the Decline dialog. */
const ReviewList = ({ status, empty }: { status: ReviewFilter; empty: string }) => {
  const { requests, error, loading, hasMore, loadMore } = useReviewRequests(status)
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [declining, setDeclining] = useState<ReviewRequest | null>(null)
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)

  const decline = async () => {
    if (!declining) return
    setBusy(true)
    try {
      await declineRequest(declining, declineReason(reason))
      success(`${declining.title} declined.`)
      setDeclining(null)
      await refresh()
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-20 w-full" />)}</div>
  return (
    <>
      {requests.length === 0 ? (
        <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{empty}</div>
      ) : (
        <Card>
          <CardContent className="py-0">
            <ul className="divide-y divide-border/70">{requests.map((r) => <ReviewItem key={r.id} request={r} onDecline={(next) => { setReason(''); setDeclining(next) }} />)}</ul>
          </CardContent>
        </Card>
      )}
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
      <ConfirmAction open={declining !== null} onOpenChange={(open) => { if (!open) setDeclining(null) }} title={declining ? `Decline ${declining.title}?` : 'Decline'}
        confirmLabel="Decline" destructive busy={busy} onConfirm={() => void decline()} confirmDisabled={reason.trim().length > DECLINE_REASON_LIMIT}>
        <div className="space-y-2">
          <p>The person who asked sees that it was declined, with your reason if you give one.</p>
          <Textarea value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Reason (optional)" aria-label="Reason" maxLength={DECLINE_REASON_LIMIT} rows={3} />
        </div>
      </ConfirmAction>
    </>
  )
}

/**
 * Requests (admin): the pending queue to approve or decline, and every
 * request with its status. Approved requests wait here until they are sent
 * to Radarr or Sonarr.
 */
export const AdminRequestsPage = () => {
  const [tab, setTab] = useState<'pending' | 'all'>('pending')
  const [filter, setFilter] = useState<ReviewFilter>('all')
  return (
    <div className="space-y-6">
      <PageHeader title="Requests" description="Approve or decline what people asked for, and see every request." />
      <Tabs value={tab} onValueChange={(next) => setTab(next as typeof tab)} className="space-y-6">
        <TabsList>
          <TabsTrigger value="pending">Pending</TabsTrigger>
          <TabsTrigger value="all">All requests</TabsTrigger>
        </TabsList>
        <TabsContent value="pending" className="space-y-4">
          {tab === 'pending' ? <ReviewList status="pending" empty="Nothing is waiting for approval." /> : null}
        </TabsContent>
        <TabsContent value="all" className="space-y-4">
          <Select value={filter} onValueChange={(next) => setFilter(next as ReviewFilter)}>
            <SelectTrigger className="w-auto" aria-label="Status"><SelectValue /></SelectTrigger>
            <SelectContent>{REVIEW_FILTERS.map((f) => <SelectItem key={f} value={f}>{FILTER_LABELS[f]}</SelectItem>)}</SelectContent>
          </Select>
          {tab === 'all' ? <ReviewList key={filter} status={filter} empty="No requests yet." /> : null}
        </TabsContent>
      </Tabs>
    </div>
  )
}

export default AdminRequestsPage
