import { useState, type ReactNode } from 'react'
import { ConfirmAction } from '../users/AccountSettings'
import { ApproveRequestDialog } from './ApproveRequestDialog'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { DECLINE_REASON_LIMIT, approveRequest, declineReason, declineRequest, retryRequest, type ReviewRequest } from '../../lib/requestReview'
import { Textarea } from '@/components/ui/textarea'

export type RequestDecisions = {
  /** True while a decision on this request is being sent. */
  busy: (request: ReviewRequest) => boolean
  approve: (request: ReviewRequest) => void
  retry: (request: ReviewRequest) => void
  /** Opens the Decline window, which asks for an optional reason. */
  decline: (request: ReviewRequest) => void
  /** Opens the Approve with options window. */
  approveWithOptions: (request: ReviewRequest) => void
  /** The Decline and Approve with options windows; render once. */
  dialogs: ReactNode
}

/** Approve, Retry, Decline and Approve with options for requests, shared by Requests and a title's Manage panel. */
export const useRequestDecisions = (onChanged?: () => Promise<unknown>): RequestDecisions => {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [sending, setSending] = useState<ReadonlySet<number>>(new Set())
  const [declining, setDeclining] = useState<ReviewRequest | null>(null)
  const [approving, setApproving] = useState<ReviewRequest | null>(null)
  const [reason, setReason] = useState('')

  const act = async (request: ReviewRequest, send: () => Promise<void>, done: string) => {
    setSending((now) => new Set(now).add(request.id))
    try {
      await send()
      success(`${request.title} ${done}.`)
      await Promise.all([refresh(), onChanged?.()])
      return true
    } catch (e) {
      error((e as Error).message)
      return false
    } finally {
      setSending((now) => { const next = new Set(now); next.delete(request.id); return next })
    }
  }

  const sendDecline = async () => {
    if (!declining) return
    if (await act(declining, () => declineRequest(declining, declineReason(reason)), 'declined')) setDeclining(null)
  }

  return {
    busy: (request) => sending.has(request.id),
    approve: (request) => void act(request, () => approveRequest(request), 'approved'),
    retry: (request) => void act(request, () => retryRequest(request), 'will be sent again'),
    decline: (request) => { setReason(''); setDeclining(request) },
    approveWithOptions: setApproving,
    dialogs: (
      <>
        <ApproveRequestDialog request={approving} onOpenChange={(open) => { if (!open) setApproving(null) }} />
        <ConfirmAction open={declining !== null} onOpenChange={(open) => { if (!open) setDeclining(null) }} title={declining ? `Decline ${declining.title}?` : 'Decline'}
          confirmLabel="Decline" destructive busy={declining !== null && sending.has(declining.id)} onConfirm={() => void sendDecline()} confirmDisabled={reason.trim().length > DECLINE_REASON_LIMIT}>
          <div className="space-y-2">
            <p>The person who asked sees that it was declined, with your reason if you give one.</p>
            <Textarea value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Reason (optional)" aria-label="Reason" maxLength={DECLINE_REASON_LIMIT} rows={3} />
          </div>
        </ConfirmAction>
      </>
    ),
  }
}
