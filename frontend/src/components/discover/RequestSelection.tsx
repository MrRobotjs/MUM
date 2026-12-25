import { useState, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { ARR_APPS, arrKindFor } from '../../lib/arrApps'
import { DECLINE_REASON_LIMIT, approveRequest, decideAll, decidedLine, declineReason, declineRequest, requestedSeasons, type ReviewRequest } from '../../lib/requestReview'
import { Poster } from '../library/LibraryOverview'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'

/** Approve and Decline for everything picked. */
const DecisionButtons = ({ count, onApprove, onDecline, className }: { count: number; onApprove: () => void; onDecline: () => void; className?: string }) => (
  <>
    <Button type="button" variant="outline" className={cn('text-destructive hover:text-destructive', className)} onClick={onDecline}><FontAwesomeIcon icon={faXmark} />Decline {count}</Button>
    <Button type="button" className={className} onClick={onApprove}><FontAwesomeIcon icon={faCheck} />Approve {count}</Button>
  </>
)

/** Above the cards: how many are picked, picking all or none, and the decision. On a phone the decision sits at the bottom of the screen, in reach of a thumb. */
export const SelectionBar = ({ picked, total, onAll, onApprove, onDecline }: { picked: number; total: number; onAll: (on: boolean) => void; onApprove: () => void; onDecline: () => void }) => (
  <>
    <div role="region" aria-label="Selected requests" className="flex min-h-14 items-center gap-3 rounded-xl border bg-surface px-4 py-2 text-sm">
      <Checkbox id="select-requests" checked={picked === 0 ? false : picked === total ? true : 'indeterminate'} onCheckedChange={(on) => onAll(on === true)} />
      <label htmlFor="select-requests" className="min-w-0 flex-1 cursor-pointer font-medium">{picked ? `${picked} of ${total} selected` : 'Select all'}</label>
      {picked ? (
        <div className="flex gap-2">
          <Button type="button" variant="ghost" onClick={() => onAll(false)}>Clear</Button>
          <div className="hidden gap-2 md:flex"><DecisionButtons count={picked} onApprove={onApprove} onDecline={onDecline} /></div>
        </div>
      ) : null}
    </div>
    {picked ? (
      <div className="fixed inset-x-0 bottom-0 z-30 m-0! flex gap-2 border-t bg-surface-raised px-4 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] md:hidden">
        <DecisionButtons count={picked} onApprove={onApprove} onDecline={onDecline} className="h-11 flex-1" />
      </div>
    ) : null}
  </>
)

/** One request in the window that asks before deciding: what it is, who asked and, when approving, the kind of Arr app it goes to. */
const DecidedRequest = ({ request, approving }: { request: ReviewRequest; approving: boolean }) => (
  <li className="flex items-center gap-3 px-3 py-2">
    <Poster url={request.poster_url} title={request.title} className={cn('w-9 shrink-0', request.media_type === 'album' ? 'aspect-square' : 'aspect-2/3')} />
    <div className="min-w-0 flex-1">
      <div className="wrap-anywhere"><span className="font-semibold text-foreground">{request.title}</span>{request.year ? ` (${request.year})` : ''}{request.is_4k ? ' · 4K' : ''}</div>
      <div className="wrap-anywhere text-muted-foreground">{[request.requested_by.name, request.media_type === 'tv' ? requestedSeasons(request.seasons) : request.artist].filter(Boolean).join(' · ')}</div>
    </div>
    {approving ? <span className="shrink-0 text-muted-foreground">{ARR_APPS[arrKindFor(request.media_type)].name}</span> : null}
  </li>
)

export type RequestSelection = {
  picked: (request: ReviewRequest) => boolean
  pick: (request: ReviewRequest, on: boolean) => void
  bar: ReactNode
  /** Asks before deciding; render once. */
  dialog: ReactNode
  /** Whether anything is picked. */
  active: boolean
}

/**
 * Picking several pending requests and deciding on them together. Each is sent
 * on its own, one after another, so one that fails doesn't hold back the rest;
 * those that failed stay picked.
 */
export const useRequestSelection = (requests: ReviewRequest[], onChanged: () => Promise<unknown>): RequestSelection => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [ids, setIds] = useState<ReadonlySet<number>>(new Set())
  // The requests as they were when asked about, so a list that changes meanwhile can't change what is confirmed.
  const [deciding, setDeciding] = useState<{ approving: boolean; requests: ReviewRequest[] } | null>(null)
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState('')
  const [sent, setSent] = useState<number | null>(null)
  const picked = requests.filter((request) => ids.has(request.id))

  const ask = (approving: boolean) => {
    setReason('')
    setDeciding({ approving, requests: picked })
    setOpen(true)
  }
  const send = async () => {
    if (!deciding || sent !== null) return
    setSent(0)
    const { approving } = deciding
    const result = await decideAll(deciding.requests, (request) => (approving ? approveRequest(request) : declineRequest(request, declineReason(reason))), setSent)
    const line = decidedLine(result, approving)
    if (result.failed.length) error(line, 12000)
    else success(line)
    setIds(new Set(result.failed.map(({ request }) => request.id)))
    setOpen(false)
    setSent(null)
    await Promise.all([refresh(), onChanged()])
  }

  const count = deciding?.requests.length ?? 0
  const verb = deciding?.approving ? 'Approve' : 'Decline'
  const sending = sent !== null
  return {
    picked: (request) => ids.has(request.id),
    pick: (request, on) => setIds((now) => { const next = new Set(now); if (on) next.add(request.id); else next.delete(request.id); return next }),
    active: picked.length > 0,
    bar: <SelectionBar picked={picked.length} total={requests.length} onAll={(on) => setIds(new Set(on ? requests.map((r) => r.id) : []))} onApprove={() => ask(true)} onDecline={() => ask(false)} />,
    dialog: (
      <ResponsiveDialog open={open} onOpenChange={(next) => { if (!sending) setOpen(next) }} icon={deciding?.approving ? faCheck : faXmark} tone={deciding?.approving ? 'default' : 'destructive'}
        title={`${verb} ${count === 1 ? '1 request' : `${count} requests`}?`} bodyClassName="space-y-4 text-sm"
        footer={[
          <Button key="cancel" type="button" variant="outline" disabled={sending} onClick={() => setOpen(false)}>Cancel</Button>,
          <Button key="confirm" type="button" variant={deciding?.approving ? 'default' : 'destructive'} disabled={sending} onClick={() => void send()}>
            {sending ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={deciding?.approving ? faCheck : faXmark} />}
            {sending ? `${Math.min(sent + 1, count)} of ${count}…` : `${verb} ${count}`}
          </Button>,
        ]}>
        <p className="text-muted-foreground">
          {deciding?.approving ? 'Each one is sent to its usual Arr app and searched for right away. To choose a folder or quality, approve that one on its own with options.'
            : 'The people who asked see that theirs was declined, with your reason if you give one.'}
        </p>
        <ul className="divide-y rounded-lg border">{deciding?.requests.map((request) => <DecidedRequest key={request.id} request={request} approving={deciding.approving} />)}</ul>
        {deciding && !deciding.approving ? (
          <Textarea value={reason} onChange={(e) => setReason(e.target.value)} disabled={sending} placeholder="Reason for all of them (optional)" aria-label="Reason" maxLength={DECLINE_REASON_LIMIT} rows={3} />
        ) : null}
      </ResponsiveDialog>
    ),
  }
}
