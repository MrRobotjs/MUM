import { useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useMyRequests, useRefreshRequests } from '../../hooks/useRequests'
import { CANCEL_MESSAGES, canWithdraw, cancelRequest, type MediaRequest } from '../../lib/requests'
import { RequestCard } from './RequestCard'
import { describeAllowance } from '../../lib/requestLimits'
import { useRequestAllowance } from '../../hooks/useRequestAllowance'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** One request: Cancel while yours is pending, Leave when you follow someone else's. */
const RequestItem = ({ request, onChanged }: { request: MediaRequest; onChanged: () => Promise<unknown> }) => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [busy, setBusy] = useState(false)

  const leave = async () => {
    setBusy(true)
    try {
      success(CANCEL_MESSAGES[await cancelRequest(request)])
      await Promise.all([refresh(), onChanged()])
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

/** What you may still request, when request limits apply to you. */
const Allowance = () => {
  const data = useRequestAllowance()
  const lines = data ? describeAllowance(data) : []
  if (lines.length === 0) return null
  return <div className="rounded-lg border bg-muted/20 px-4 py-3 text-sm text-muted-foreground">{lines.map((line) => <p key={line}>{line}</p>)}</div>
}

/** The requests you made or follow, newest first. */
export const MyRequests = () => {
  const { requests, error, loading, hasMore, loadMore, refresh } = useMyRequests()
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading || !requests) return <div className="space-y-3">{Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  if (requests.length === 0) return <div className="space-y-3"><Allowance /><div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">You haven’t requested anything yet. Open a title to request it.</div></div>
  return (
    <div className="space-y-3">
      <Allowance />
      <ul className="space-y-3">{requests.map((r) => <RequestItem key={r.id} request={r} onChanged={refresh} />)}</ul>
      {hasMore ? <div className="flex justify-center"><Button variant="outline" size="sm" onClick={loadMore}>Show more</Button></div> : null}
    </div>
  )
}

export default MyRequests
