import { useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useMyRequests, useRefreshRequests } from '../../hooks/useRequests'
import { CANCEL_MESSAGES, cancelRequest, type MediaRequest, type RequestFilters } from '../../lib/requests'
import { describeAllowance } from '../../lib/requestLimits'
import { useRequestAllowance } from '../../hooks/useRequestAllowance'
import { EmptyRequests, RequestListError, RowSkeletons, ShowMore } from './RequestListState'
import { MyRequestRow, RowList } from './RequestRow'

const RequestItem = ({ request, onChanged }: { request: MediaRequest; onChanged: () => Promise<unknown> }) => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [busy, setBusy] = useState(false)

  const withdraw = async () => {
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

  return <MyRequestRow request={request} busy={busy} onWithdraw={() => void withdraw()} />
}

/** What you may still request, when request limits apply to you. */
const Allowance = () => {
  const data = useRequestAllowance()
  const lines = data ? describeAllowance(data) : []
  if (lines.length === 0) return null
  return <div className="rounded-lg border bg-muted/20 px-4 py-3 text-sm text-muted-foreground">{lines.map((line) => <p key={line}>{line}</p>)}</div>
}

/** The requests you made or follow. */
export const MyRequests = ({ filters }: { filters: RequestFilters }) => {
  const { requests, error, loading, hasMore, loadMore, refresh } = useMyRequests(filters)
  if (error) return <RequestListError error={error} />
  return (
    <div className="space-y-4">
      <Allowance />
      {loading || !requests ? <RowSkeletons />
        : requests.length === 0 ? <EmptyRequests filters={filters}>You haven’t requested anything yet. Open a title to request it.</EmptyRequests>
          : <RowList>{requests.map((r) => <RequestItem key={r.id} request={r} onChanged={refresh} />)}</RowList>}
      {hasMore ? <ShowMore onClick={loadMore} /> : null}
    </div>
  )
}

export default MyRequests
