import { useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useMyRequests, useRefreshRequests } from '../../hooks/useRequests'
import { CANCEL_MESSAGES, canWithdraw, cancelRequest, type MediaRequest } from '../../lib/requests'
import { RequestCard } from './RequestCard'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** One request: Cancel while yours is pending, Leave when you follow someone else's. */
const RequestItem = ({ request }: { request: MediaRequest }) => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [busy, setBusy] = useState(false)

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
    <RequestCard request={request}
      actions={canWithdraw(request) ? <Button variant="outline" className="sm:col-span-2" onClick={leave} disabled={busy}>{request.following ? 'Leave' : 'Cancel request'}</Button> : undefined} />
  )
}

/** The requests you made or follow, newest first. */
export const MyRequests = () => {
  const { requests, error, loading, hasMore, loadMore } = useMyRequests()
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  if (requests.length === 0) return <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">You haven’t requested anything yet. Open a title to request it.</div>
  return (
    <div className="space-y-3">
      <ul className="space-y-3">{requests.map((r) => <RequestItem key={r.id} request={r} />)}</ul>
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
    </div>
  )
}

export default MyRequests
