import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faTrash } from '@fortawesome/free-solid-svg-icons'
import { ConfirmAction } from '../users/AccountSettings'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { deleteRequest, fetchRequestDeletion, requestedSeasons, type RequestDeletion, type ReviewRequest } from '../../lib/requestReview'
import { getAuthSnapshot } from '../../store/authStore'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'

type Props = {
  request: ReviewRequest
  disabled: boolean
  onChanged?: () => Promise<unknown>
  compact?: boolean
}

export function DeleteRequestButton({ request, disabled, onChanged, compact }: Props) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button variant="outline" size={compact ? 'sm' : 'default'} className={compact ? undefined : 'sm:col-span-2'}
        disabled={disabled} onClick={() => setOpen(true)}>
        <FontAwesomeIcon icon={faTrash} />Delete request
      </Button>
      {open ? <DeleteRequestDialog request={request} onChanged={onChanged} close={() => setOpen(false)} /> : null}
    </>
  )
}

/** Asks before deleting a request, and says what happens in its Arr app. */
export function DeleteRequestDialog({ request, onChanged, close }: Pick<Props, 'request' | 'onChanged'> & { close: () => void }) {
  const { success, error } = useAlerts()
  const refresh = useRefreshRequests()
  const [original] = useState(request)
  const [generation] = useState(() => getAuthSnapshot().generation)
  const [details, setDetails] = useState<RequestDeletion | null>(null)
  const [failure, setFailure] = useState('')
  const [chosen, setChosen] = useState(false)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    void fetchRequestDeletion(original, controller.signal).then(setDetails, (err: Error) => {
      if (!controller.signal.aborted) setFailure(err.message)
    })
    return () => controller.abort()
  }, [original])

  const changed = original.revision !== request.revision || original.created_at !== request.created_at || generation !== getAuthSnapshot().generation
  const action = details?.action === 'movie' ? 'Remove the movie from' : details?.action === 'seasons'
    ? 'Unmonitor the requested seasons in' : 'Unmonitor the album in'
  const canRemove = details?.can_remove && !details.blocked && details.mode !== 'mum'
  const confirm = async () => {
    if (!details || details.blocked || busy || changed || failure || generation !== getAuthSnapshot().generation) return
    setBusy(true)
    try {
      await deleteRequest(original, details, chosen)
      if (generation === getAuthSnapshot().generation) {
        success(`Deleted the request for ${original.title}.`)
        close()
      }
    } catch (err) {
      if (generation === getAuthSnapshot().generation) {
        error((err as Error).message)
        close()
      }
    } finally {
      setBusy(false)
      if (generation === getAuthSnapshot().generation) {
        void Promise.all([refresh(), onChanged?.()]).catch(() => error('Couldn’t refresh requests. Reload the page to check the result.'))
      }
    }
  }

  return (
    <ConfirmAction open onOpenChange={(next) => { if (!next) close() }} title={`Delete the request for ${original.title}?`}
      confirmLabel="Delete request" destructive busy={busy} confirmDisabled={!details || details.blocked || changed || !!failure}
      onConfirm={() => void confirm()}>
      <div className="space-y-3">
        <p>{[original.requested_by.name, original.artist, requestedSeasons(original.seasons), original.is_4k && '4K'].filter(Boolean).join(' · ')}</p>
        <p>This permanently deletes the request from MUM for the requester and everyone following it.</p>
        {failure || changed ? <p role="alert" className="text-destructive">{failure || 'This request changed. Close this window and review it again.'}</p>
          : !details ? <p role="status">Checking deletion options…</p> : (
            <>
              {details.reason ? <p role="status" className="font-medium text-foreground">{details.reason}</p> : null}
              {canRemove && details.mode === 'ask' ? (
                <Label className="flex items-center gap-2">
                  <Checkbox checked={chosen} onCheckedChange={(value) => setChosen(value === true)} disabled={busy} />
                  {action} {details.app_name}
                </Label>
              ) : canRemove ? <p>{action} {details.app_name}.</p>
                : !details.blocked ? <p>Only the MUM request will be deleted.</p> : null}
              <p>Existing files are kept. Active downloads may continue.</p>
            </>
          )}
      </div>
    </ConfirmAction>
  )
}
