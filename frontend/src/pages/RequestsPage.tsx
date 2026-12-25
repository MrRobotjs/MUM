import { useNavigate, useSearch } from '@tanstack/react-router'
import { PageHeader } from '../components'
import { BlocklistList } from '../components/discover/BlocklistList'
import { MyRequests } from '../components/discover/MyRequests'
import { RequestCard } from '../components/discover/RequestCard'
import { useRequestDecisions } from '../components/discover/RequestDecisions'
import { EmptyRequests, RequestListError, RowSkeletons, ShowMore } from '../components/discover/RequestListState'
import { ReviewRow, RowList } from '../components/discover/RequestRow'
import { RequestsToolbar } from '../components/discover/RequestsToolbar'
import { useRequestSelection } from '../components/discover/RequestSelection'
import { useAuth } from '../contexts/AuthContext'
import { useRequestCounts, useReviewRequests } from '../hooks/useRequestReview'
import type { ReviewFilter, ReviewRequest } from '../lib/requestReview'
import { openRequestsTab, requestsSearch, requestsTabs, type RequestsQuery, type RequestsTab } from '../lib/requestsPage'
import { appPaths } from '../router/appLinks'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

const TAB_LABELS: Record<RequestsTab, string> = { pending: 'Pending', failed: 'Failed', all: 'All requests', mine: 'My requests', blocklist: 'Blocklist' }

/** One column on a phone, two on a tablet and three on a wide screen, by the room there is. */
const CARD_GRID = 'grid gap-4 @xl:grid-cols-2 @5xl:grid-cols-3'

const NONE: ReviewRequest[] = []

const EMPTY = { pending: 'Nothing is waiting for approval.', failed: 'Nothing has failed.', all: 'No requests yet.' }

/** Everyone's requests on one tab: pending ones as cards to decide on, the rest as rows. */
const ReviewList = ({ tab, query }: { tab: 'pending' | 'failed' | 'all'; query: RequestsQuery }) => {
  const status: ReviewFilter = tab === 'all' ? query.status ?? 'all' : tab
  const { requests, error, loading, hasMore, loadMore, refresh } = useReviewRequests(status, query)
  const decisions = useRequestDecisions(refresh)
  const selection = useRequestSelection(requests ?? NONE, refresh)
  const { hasPermission } = useAuth()
  const canReviewRequests = hasPermission('review_requests')
  const canDeleteRequests = hasPermission('delete_requests')

  if (error) return <RequestListError error={error} />
  if (loading || !requests) {
    return tab === 'pending'
      ? <div className="@container"><div className={CARD_GRID}>{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-60 w-full rounded-xl" />)}</div></div>
      : <RowSkeletons />
  }
  const selecting = tab === 'pending' && canReviewRequests && requests.length > 0
  const items = requests.map((r) => {
    const props = { request: r, decisions: canReviewRequests ? decisions : null, onDeleted: canDeleteRequests ? refresh : undefined }
    return tab === 'pending' ? <RequestCard key={r.id} {...props} selection={selecting ? { checked: selection.picked(r), toggle: (on) => selection.pick(r, on) } : undefined} /> : <ReviewRow key={r.id} {...props} />
  })
  return (
    <>
      {selecting ? selection.bar : null}
      {requests.length === 0 ? <EmptyRequests filters={query}>{EMPTY[tab]}</EmptyRequests>
        : tab === 'pending' ? <div className="@container"><ul className={CARD_GRID}>{items}</ul></div>
          : <RowList>{items}</RowList>}
      {hasMore ? <ShowMore onClick={loadMore} /> : null}
      {/* Room for the buttons at the bottom of a phone's screen. */}
      {selecting && selection.active ? <div aria-hidden="true" className="h-16 md:hidden" /> : null}
      {canReviewRequests ? decisions.dialogs : null}
      {tab === 'pending' && canReviewRequests ? selection.dialog : null}
    </>
  )
}

/**
 * Requests: the pending queue to approve or decline, requests that couldn't be
 * sent, every request with its status, your own requests, and the titles
 * nobody can request. Approved requests are sent to the Arr app that takes
 * requests of their type and quality (standard or 4K), or to the app, profile,
 * folder and tags chosen with Approve with options; a failed one says why and
 * can be retried or declined. The tab, search and filters are kept in the
 * address, so each can be linked to.
 */
export const RequestsPage = () => {
  const { isAdministrator, hasPermission } = useAuth()
  const canReviewRequests = hasPermission('review_requests')
  const canViewRequests = hasPermission('view_requests')
  const access = { view: canViewRequests, review: canReviewRequests, administrator: isAdministrator }
  const query = requestsSearch(useSearch({ strict: false }) as Record<string, unknown>)
  const navigate = useNavigate()
  const counts = useRequestCounts(canViewRequests)
  const tabs = requestsTabs(access, counts?.failed ?? 0, query.tab)
  const tab = openRequestsTab(query.tab, tabs, access)
  // The tab is in every address, so a link opens the same list for everyone.
  const open = (change: Partial<RequestsQuery>, replace: boolean) => void navigate({ to: appPaths.requests, search: requestsSearch({ ...query, tab, ...change }), replace })
  const badges: Partial<Record<RequestsTab, number>> = { pending: counts?.pending, failed: counts?.failed }

  return (
    <div className="space-y-6">
      <PageHeader title="Requests" description={canReviewRequests ? 'Track your requests, approve or decline requests and see what happened to them.' : canViewRequests ? 'Track your requests and see requests from other people.' : 'Track the movies, shows and albums you’ve requested or follow.'} />
      <Tabs value={tab} onValueChange={(next) => open({ tab: next as RequestsTab }, false)} className="gap-4">
        <div className="flex flex-wrap items-center gap-3">
          <TabsList className="max-w-full justify-start overflow-x-auto">
            {tabs.map((t) => (
              <TabsTrigger key={t} value={t} className="flex-none px-3">
                {TAB_LABELS[t]}
                {badges[t] ? <span className={cn('min-w-5 rounded-full px-1.5 py-0.5 text-center text-xs leading-none font-semibold tabular-nums', t === 'failed' ? 'bg-destructive text-white' : 'bg-muted-foreground/25')}>{badges[t]}</span> : null}
              </TabsTrigger>
            ))}
          </TabsList>
          <RequestsToolbar query={query} people={tab !== 'mine'} status={tab === 'all'} onChange={(change) => open(change, true)} />
        </div>
        <TabsContent key={tab} value={tab} className="space-y-4">
          {tab === 'mine' ? <MyRequests filters={query} /> : tab === 'blocklist' ? <BlocklistList filters={query} /> : <ReviewList tab={tab} query={query} />}
        </TabsContent>
      </Tabs>
    </div>
  )
}

export default RequestsPage
