import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { BLOCK_REASON_MAX, blockReasonProblem, blockTitle, unblockTitle } from '../../lib/requestBlocklist'
import type { DescribedTitleRef, TitleRef } from '../../lib/requests'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { faBan } from '@fortawesome/free-solid-svg-icons'

/** Lets a blocked title be requested again, for title pages, posters and the blocklist. */
export function useUnblockTitle() {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [unblocking, setUnblocking] = useState(false)
  const unblock = async (title: TitleRef & { title: string }) => {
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
export const BlockTitleDialog = ({ title, open, onOpenChange }: { title: DescribedTitleRef & { title: string }; open: boolean; onOpenChange: (open: boolean) => void }) => {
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
          placeholder="Requesters see it on the declined request; people who can block titles see it here and on the blocklist." />
        {problem ? <p className="text-xs text-destructive">{problem}</p> : null}
      </div>
    </ResponsiveDialog>
  )
}

/** The button on a title's page for people with Block Titles: block it from requests, or unblock it. */
export const BlockTitleButton = ({ title }: { title: DescribedTitleRef & { title: string; blocked: boolean } }) => {
  const { hasPermission } = useAuth()
  const { unblock, unblocking } = useUnblockTitle()
  const [blocking, setBlocking] = useState(false)
  if (!hasPermission('block_titles')) return null
  if (title.blocked) return <Button variant="outline" onClick={() => void unblock(title)} disabled={unblocking}>{unblocking ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faBan} />}Unblock</Button>
  return (
    <>
      <Button variant="outline" size="icon" onClick={() => setBlocking(true)} aria-label="Block requests" title="Block requests"><FontAwesomeIcon icon={faBan} /></Button>
      <BlockTitleDialog title={title} open={blocking} onOpenChange={setBlocking} />
    </>
  )
}

/** What a blocked title's page says about it. */
export const BlockedNote = ({ reason }: { reason: string | null }) => (
  <p className="text-sm text-muted-foreground">{`Blocked from requests${reason ? `: ${reason}` : ''}. Members don’t see it.`}</p>
)
