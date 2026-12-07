import { useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useMyRequests, useRefreshRequests } from '../../hooks/useRequests'
import { MEDIA_TYPE_LABELS } from '../../lib/discover'
import { CANCEL_MESSAGES, REQUEST_STATUS_LABELS, canWithdraw, cancelRequest, describeRequestedSeasons, type MediaRequest } from '../../lib/requests'
import { Poster } from '../library/LibraryOverview'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** One request: Cancel while yours is pending, Leave when you follow someone else's. */
const RequestItem = ({ request }: { request: MediaRequest }) => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const { formatRelative } = useAccountDisplay()
  const [busy, setBusy] = useState(false)
  const seasons = request.media_type === 'tv' ? describeRequestedSeasons(request.seasons) : null

  const leave = async () => {
    setBusy(true)
    try {
      success(CANCEL_MESSAGES[await cancelRequest(request)])
      await refresh()
    } catch (e) {
      error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <li className="flex gap-3 py-3">
      <Poster url={request.poster_url} title={request.title} className="aspect-2/3 w-12 shrink-0" />
      <div className="min-w-0 flex-1 space-y-1">
        <div className="truncate text-sm font-medium" title={request.title}>{request.title}{request.year ? ` (${request.year})` : ''}</div>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <Badge variant="secondary">{REQUEST_STATUS_LABELS[request.status]}</Badge>
          <span>{MEDIA_TYPE_LABELS[request.media_type]}{seasons ? ` · ${seasons}` : ''}</span>
          <span>{request.following ? 'Following' : 'Requested'} {formatRelative(request.created_at)}</span>
        </div>
        {request.decline_reason ? <p className="text-xs text-muted-foreground">{request.decline_reason}</p> : null}
      </div>
      {canWithdraw(request) ? (
        <Button variant="outline" size="sm" className="self-center" onClick={leave} disabled={busy}>{request.following ? 'Leave' : 'Cancel'}</Button>
      ) : null}
    </li>
  )
}

/** The requests you made or follow, newest first. */
export const MyRequests = () => {
  const { requests, error, loading, hasMore, loadMore } = useMyRequests()
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-16 w-full" />)}</div>
  if (requests.length === 0) return <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">You haven’t requested anything yet. Open a title to request it.</div>
  return (
    <div className="space-y-3">
      <ul className="divide-y divide-border/70">{requests.map((r) => <RequestItem key={r.id} request={r} />)}</ul>
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
    </div>
  )
}

export default MyRequests
