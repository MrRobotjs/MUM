import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faRotateRight, faSliders, faXmark } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { DeleteRequestButton } from '../components/discover/DeleteRequestButton'
import { RequestCard } from '../components/discover/RequestCard'
import { MyRequests } from '../components/discover/MyRequests'
import { useRequestDecisions, type RequestDecisions } from '../components/discover/RequestDecisions'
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

const ReviewItem = ({ request, decisions, onDeleted }: {
  request: ReviewRequest
  decisions: RequestDecisions | null
  onDeleted?: () => Promise<unknown>
}) => {
  const review = decisions && (request.status === 'pending' || request.status === 'failed') ? decisions : null
  const busy = decisions?.busy(request) ?? false
  return (
    <RequestCard request={request} requestedBy={request.requested_by}
      decided={request.decided_by && request.decided_at ? { by: request.decided_by, at: request.decided_at } : null} failure={request.failure} searching={request.searching} arr={request.arr}
      actions={review || onDeleted ? (
        <>
          {review ? (
            <>
              {request.status === 'pending'
                ? <Button onClick={() => review.approve(request)} disabled={busy}><FontAwesomeIcon icon={faCheck} />Approve</Button>
                : <Button onClick={() => review.retry(request)} disabled={busy}><FontAwesomeIcon icon={faRotateRight} />Retry</Button>}
              <Button variant="destructive" onClick={() => review.decline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
              {request.status === 'pending'
                ? <Button variant="outline" className="sm:col-span-2" onClick={() => review.approveWithOptions(request)} disabled={busy}><FontAwesomeIcon icon={faSliders} />Approve with options</Button>
                : null}
            </>
          ) : null}
          {onDeleted ? <DeleteRequestButton request={request} disabled={busy} onChanged={onDeleted} /> : null}
        </>
      ) : undefined} />
  )
}

/** Requests with one status, with Show more and the Decline dialog. */
const ReviewList = ({ status, empty }: { status: ReviewFilter; empty: string }) => {
  const { requests, error, loading, hasMore, loadMore, refresh } = useReviewRequests(status)
  const decisions = useRequestDecisions(refresh)
  const { hasPermission } = useAuth()
  const canReviewRequests = hasPermission('review_requests')
  const canDeleteRequests = hasPermission('delete_requests')

  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  return (
    <>
      {requests.length === 0 ? (
        <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{empty}</div>
      ) : (
        <ul className="space-y-3">{requests.map((r) => <ReviewItem key={r.id} request={r} decisions={canReviewRequests ? decisions : null} onDeleted={canDeleteRequests ? refresh : undefined} />)}</ul>
      )}
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
      {canReviewRequests ? decisions.dialogs : null}
    </>
  )
}

/**
 * Requests: personal requests, the pending queue to approve or decline, and every
 * request with its status. Approved requests are sent to the Arr
 * app that takes requests of their type and quality (standard or 4K), or to the app,
 * profile, folder and tags chosen with Approve with options; a failed one
 * says why and can be retried or declined. A
 * sent request shows how Keep searching has looked for it, and is flagged
 * when it still hasn't arrived after 14 days. Blocklist lists the titles
 * nobody can request.
 */
type RequestsTab = 'mine' | 'pending' | 'all' | 'blocklist'

export const RequestsPage = () => {
  // The Blocklist is administrators' only.
  const { isAdministrator, hasPermission } = useAuth()
  const canReviewRequests = hasPermission('review_requests')
  const canViewRequests = hasPermission('view_requests')
  const tabs: RequestsTab[] = ['mine']
  if (canViewRequests) tabs.push('pending', 'all')
  if (isAdministrator) tabs.push('blocklist')
  const [selectedTab, setTab] = useState<RequestsTab | null>(null)
  const tab = selectedTab && tabs.includes(selectedTab) ? selectedTab : canReviewRequests ? 'pending' : 'mine'
  const [filter, setFilter] = useState<ReviewFilter>('all')
  return (
    <div className="space-y-6">
      <PageHeader title="Requests" description={canReviewRequests ? 'Track your requests, approve or decline requests and see what happened to them.' : canViewRequests ? 'Track your requests and see requests from other people.' : 'Track the movies, shows and albums you’ve requested or follow.'} />
      <Tabs value={tab} onValueChange={(next) => setTab(next as RequestsTab)} className="space-y-6">
        <TabsList className="max-w-full justify-start overflow-x-auto">
          <TabsTrigger value="mine">My requests</TabsTrigger>
          {canViewRequests ? <TabsTrigger value="pending">Pending</TabsTrigger> : null}
          {canViewRequests ? <TabsTrigger value="all">All requests</TabsTrigger> : null}
          {isAdministrator ? <TabsTrigger value="blocklist">Blocklist</TabsTrigger> : null}
        </TabsList>
        <TabsContent value="mine">
          {tab === 'mine' ? <MyRequests /> : null}
        </TabsContent>
        {canViewRequests ? <TabsContent value="pending" className="space-y-4">
          {tab === 'pending' ? <ReviewList status="pending" empty="Nothing is waiting for approval." /> : null}
        </TabsContent> : null}
        {canViewRequests ? <TabsContent value="all" className="space-y-4">
          <Select value={filter} onValueChange={(next) => setFilter(next as ReviewFilter)}>
            <SelectTrigger className="w-auto" aria-label="Status"><SelectValue /></SelectTrigger>
            <SelectContent>{REVIEW_FILTERS.map((f) => <SelectItem key={f} value={f}>{FILTER_LABELS[f]}</SelectItem>)}</SelectContent>
          </Select>
          {tab === 'all' ? <ReviewList key={filter} status={filter} empty="No requests yet." /> : null}
        </TabsContent> : null}
        {isAdministrator ? <TabsContent value="blocklist" className="space-y-4">
          {tab === 'blocklist' ? <BlocklistList /> : null}
        </TabsContent> : null}
      </Tabs>
    </div>
  )
}

export default RequestsPage
