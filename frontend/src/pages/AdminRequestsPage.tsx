import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faRotateRight, faSliders, faXmark } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { RequestCard } from '../components/discover/RequestCard'
import { useRequestDecisions, type RequestDecisions } from '../components/discover/RequestDecisions'
import { StuckDownloadsList } from '../components/discover/StuckDownloadsList'
import { BlocklistList } from '../components/discover/BlocklistList'
import { useAuth } from '../contexts/AuthContext'
import { useReviewRequests } from '../hooks/useRequestReview'
import { REQUEST_STATUS_LABELS } from '../lib/requests'
import { REVIEW_FILTERS, type ReviewFilter, type ReviewRequest } from '../lib/requestReview'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

const FILTER_LABELS: Record<ReviewFilter, string> = { all: 'All statuses', ...REQUEST_STATUS_LABELS }

/**
 * One request: what was asked for, by whom and when, with Approve, Approve with
 * options and Decline while it's pending, or Retry when it failed, for people
 * who manage requests (decisions); View Requests holders only see it.
 */
const ReviewItem = ({ request, decisions }: { request: ReviewRequest; decisions: RequestDecisions | null }) => {
  const busy = decisions?.busy(request) ?? false
  return (
    <RequestCard request={request} requestedBy={request.requested_by}
      decided={request.decided_by && request.decided_at ? { by: request.decided_by, at: request.decided_at } : null} failure={request.failure} searching={request.searching} arr={request.arr}
      actions={decisions && (request.status === 'pending' || request.status === 'failed') ? (
        <>
          {request.status === 'pending'
            ? <Button className="bg-green-600 text-white hover:bg-green-700" onClick={() => decisions.approve(request)} disabled={busy}><FontAwesomeIcon icon={faCheck} />Approve</Button>
            : <Button onClick={() => decisions.retry(request)} disabled={busy}><FontAwesomeIcon icon={faRotateRight} />Retry</Button>}
          <Button variant="destructive" onClick={() => decisions.decline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
          {request.status === 'pending'
            ? <Button variant="outline" className="sm:col-span-2" onClick={() => decisions.approveWithOptions(request)} disabled={busy}><FontAwesomeIcon icon={faSliders} />Approve with options</Button>
            : null}
        </>
      ) : undefined} />
  )
}

/** Requests with one status, with Show more and the Decline dialog. */
const ReviewList = ({ status, empty }: { status: ReviewFilter; empty: string }) => {
  const { requests, error, loading, hasMore, loadMore } = useReviewRequests(status)
  const decisions = useRequestDecisions()
  const { canManageRequests } = useAuth()

  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  return (
    <>
      {requests.length === 0 ? (
        <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{empty}</div>
      ) : (
        <ul className="space-y-3">{requests.map((r) => <ReviewItem key={r.id} request={r} decisions={canManageRequests ? decisions : null} />)}</ul>
      )}
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
      {decisions.dialogs}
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
 * Radarr and Sonarr are stuck on and what was removed lately. Blocklist lists
 * the titles nobody can request.
 */
export const AdminRequestsPage = () => {
  // Stuck downloads and the Blocklist are administrators' only.
  const { isAdministrator, canManageRequests } = useAuth()
  const [tab, setTab] = useState<'pending' | 'all' | 'stuck' | 'blocklist'>('pending')
  const [filter, setFilter] = useState<ReviewFilter>('all')
  return (
    <div className="space-y-6">
      <PageHeader title="Requests" description={canManageRequests ? 'Approve or decline what people asked for, and see every request.' : 'Every request people made, and what happened to it.'} />
      <Tabs value={tab} onValueChange={(next) => setTab(next as typeof tab)} className="space-y-6">
        <TabsList>
          <TabsTrigger value="pending">Pending</TabsTrigger>
          <TabsTrigger value="all">All requests</TabsTrigger>
          {isAdministrator ? <TabsTrigger value="stuck">Stuck downloads</TabsTrigger> : null}
          {isAdministrator ? <TabsTrigger value="blocklist">Blocklist</TabsTrigger> : null}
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
          {tab === 'stuck' && isAdministrator ? <StuckDownloadsList /> : null}
        </TabsContent>
        <TabsContent value="blocklist" className="space-y-4">
          {tab === 'blocklist' && isAdministrator ? <BlocklistList /> : null}
        </TabsContent>
      </Tabs>
    </div>
  )
}

export default AdminRequestsPage
