import { useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { BLOCK_REASON_MAX, blockReasonProblem, blockTitle, unblockTitle } from '../../lib/requestBlocklist'
import type { DiscoverTitle } from '../../lib/discover'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { faBan } from '@fortawesome/free-solid-svg-icons'

/** Lets a blocked title be requested again, for the title page and posters. */
export function useUnblockTitle() {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [unblocking, setUnblocking] = useState(false)
  const unblock = async (title: DiscoverTitle) => {
    setUnblocking(true)
    try {
      await unblockTitle(title)
      success(`${title.title} can be requested again.`)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      setUnblocking(false)
    }
  }
  return { unblock, unblocking }
}

/**
 * Blocks a title from requests, with an optional reason administrators see.
 * Nobody can request it, members no longer see it in Discover, and its
 * pending requests are declined.
 */
export const BlockTitleDialog = ({ title, open, onOpenChange }: { title: DiscoverTitle; open: boolean; onOpenChange: (open: boolean) => void }) => {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const problem = blockReasonProblem(reason)
  const block = async () => {
    setBusy(true)
    try {
      const declined = await blockTitle(title, reason)
      success(declined === 0 ? `${title.title} is blocked from requests.`
        : `${title.title} is blocked from requests; ${declined} pending ${declined === 1 ? 'request was' : 'requests were'} declined.`)
      setReason('')
      onOpenChange(false)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      setBusy(false)
    }
  }
  return (
    <ResponsiveDialog icon={faBan} tone="destructive" open={open} onOpenChange={onOpenChange} title={`Block ${title.title}?`}
      description="Nobody can request it and members won’t see it in Discover. Pending requests for it are declined."
      footer={
        <>
          <Button variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button variant="destructive" disabled={busy || problem !== null} onClick={() => void block()}>{busy ? <Spinner className="size-4" /> : null}Block</Button>
        </>
      }>
      <div className="space-y-2">
        <Label htmlFor="block-reason">Reason <span className="font-normal text-muted-foreground">(optional)</span></Label>
        <Textarea id="block-reason" rows={3} maxLength={BLOCK_REASON_MAX} value={reason} disabled={busy} onChange={(e) => setReason(e.target.value)}
          placeholder="Requesters see it on the declined request; administrators see it here and on the blocklist." />
        {problem ? <p className="text-xs text-destructive">{problem}</p> : null}
      </div>
    </ResponsiveDialog>
  )
}
