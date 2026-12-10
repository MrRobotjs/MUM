import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faRotateRight, faSliders, faXmark } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ConfirmAction } from '../components/users/AccountSettings'
import { ApproveRequestDialog } from '../components/discover/ApproveRequestDialog'
import { RequestCard } from '../components/discover/RequestCard'
import { StuckDownloadsList } from '../components/discover/StuckDownloadsList'
import { useAlerts } from '../contexts/AlertContext'
import { useRefreshRequests } from '../hooks/useRequests'
import { useReviewRequests } from '../hooks/useRequestReview'
import { REQUEST_STATUS_LABELS } from '../lib/requests'
import { DECLINE_REASON_LIMIT, REVIEW_FILTERS, approveRequest, declineReason, declineRequest, retryRequest, type ReviewFilter, type ReviewRequest } from '../lib/requestReview'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { IssueList } from '../components/discover/IssueList'

const FILTER_LABELS: Record<ReviewFilter, string> = { all: 'All statuses', ...REQUEST_STATUS_LABELS }

/** One request: what was asked for, by whom and when, with Approve, Approve with options and Decline while it's pending. */
const ReviewItem = ({ request, onDecline, onApproveWithOptions }: { request: ReviewRequest; onDecline: (request: ReviewRequest) => void; onApproveWithOptions: (request: ReviewRequest) => void }) => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [busy, setBusy] = useState(false)

  const act = async (send: (request: ReviewRequest) => Promise<void>, done: string) => {
    setBusy(true)
    try {
      await send(request)
      success(`${request.title} ${done}.`)
      await refresh()
    } catch (e) {
      error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <RequestCard request={request} requestedBy={request.requested_by}
      decided={request.decided_by && request.decided_at ? { by: request.decided_by, at: request.decided_at } : null} failure={request.failure} searching={request.searching} arr={request.arr}
      actions={request.status === 'pending' || request.status === 'failed' ? (
        <>
          {request.status === 'pending'
            ? <Button className="bg-green-600 text-white hover:bg-green-700" onClick={() => void act((r) => approveRequest(r), 'approved')} disabled={busy}><FontAwesomeIcon icon={faCheck} />Approve</Button>
            : <Button onClick={() => void act(retryRequest, 'will be sent again')} disabled={busy}><FontAwesomeIcon icon={faRotateRight} />Retry</Button>}
          <Button variant="destructive" onClick={() => onDecline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
          {request.status === 'pending'
            ? <Button variant="outline" className="sm:col-span-2" onClick={() => onApproveWithOptions(request)} disabled={busy}><FontAwesomeIcon icon={faSliders} />Approve with options</Button>
            : null}
        </>
      ) : undefined} />
  )
}

/** Requests with one status, with Show more and the Decline dialog. */
const ReviewList = ({ status, empty }: { status: ReviewFilter; empty: string }) => {
  const { requests, error, loading, hasMore, loadMore } = useReviewRequests(status)
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [declining, setDeclining] = useState<ReviewRequest | null>(null)
  const [approving, setApproving] = useState<ReviewRequest | null>(null)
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
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  return (
    <>
      {requests.length === 0 ? (
        <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{empty}</div>
      ) : (
        <ul className="space-y-3">{requests.map((r) => <ReviewItem key={r.id} request={r} onDecline={(next) => { setReason(''); setDeclining(next) }} onApproveWithOptions={setApproving} />)}</ul>
      )}
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
      <ApproveRequestDialog request={approving} onOpenChange={(open) => { if (!open) setApproving(null) }} />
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
 * request with its status. Approved requests are sent to the default Radarr
 * or Sonarr server of their quality (standard or 4K), or to the server,
 * profile, folder and tags chosen with Approve with options; a failed one
 * says why and can be retried or declined. A
 * sent request shows how Keep searching has looked for it, and is flagged
 * when it still hasn't arrived after 14 days. Stuck downloads lists what
 * Radarr and Sonarr are stuck on and what was removed lately. Issues lists
 * the problems people reported, open ones first.
 */
export const AdminRequestsPage = () => {
  const [tab, setTab] = useState<'pending' | 'all' | 'stuck' | 'issues'>('pending')
  const [issues, setIssues] = useState<'open' | 'closed'>('open')
  const [filter, setFilter] = useState<ReviewFilter>('all')
  return (
    <div className="space-y-6">
      <PageHeader title="Requests" description="Approve or decline what people asked for, and see every request." />
      <Tabs value={tab} onValueChange={(next) => setTab(next as typeof tab)} className="space-y-6">
        <TabsList>
          <TabsTrigger value="pending">Pending</TabsTrigger>
          <TabsTrigger value="all">All requests</TabsTrigger>
          <TabsTrigger value="stuck">Stuck downloads</TabsTrigger>
          <TabsTrigger value="issues">Issues</TabsTrigger>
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
        <TabsContent value="stuck" className="space-y-4">
          {tab === 'stuck' ? <StuckDownloadsList /> : null}
        </TabsContent>
        <TabsContent value="issues" className="space-y-4">
          <Select value={issues} onValueChange={(next) => setIssues(next as typeof issues)}>
            <SelectTrigger className="w-auto" aria-label="Issue status"><SelectValue /></SelectTrigger>
            <SelectContent><SelectItem value="open">Open</SelectItem><SelectItem value="closed">Fixed and won’t fix</SelectItem></SelectContent>
          </Select>
          {tab === 'issues' ? <IssueList key={issues} filter={{ scope: 'all', status: issues }} showReporter empty={issues === 'open' ? 'No open issues.' : 'No closed issues yet.'} /> : null}
        </TabsContent>
      </Tabs>
    </div>
  )
}

export default AdminRequestsPage
