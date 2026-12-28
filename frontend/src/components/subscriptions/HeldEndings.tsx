import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ConfirmAction } from '../users/AccountSettings'
import { useAlerts } from '../../contexts'
import { endHeldMembers, type PlanMember } from '../../lib/planMembers'

const NAMES_SHOWN = 10

/** Many plans ended at once: nobody loses access until someone who may change them says so. Endings the person looking can't decide are only listed. */
export function HeldEndings({ members: held, refresh }: { members: PlanMember[]; refresh: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const decides = held.some((m) => m.can_change)
  const members = decides ? held.filter((m) => m.can_change) : held
  const count = members.length === 1 ? '1 person' : `${members.length} people`

  const end = async () => {
    setBusy(true)
    try {
      await endHeldMembers(members)
      success(`Ending the access of ${count}.`)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      setBusy(false)
      setAsking(false)
    }
  }

  return (
    <>
      <Alert variant="warning">
        <FontAwesomeIcon icon={faTriangleExclamation} />
        <AlertTitle>{count} waiting for {decides ? 'you' : 'a decision'}</AlertTitle>
        <AlertDescription>
          <p>Many plans ended at once, so MUM didn’t take anyone’s access.{decides ? ' Renew the people who should stay, then end the access of the rest.' : ''}</p>
          {decides ? <Button type="button" variant="outline" size="sm" className="mt-2" onClick={() => setAsking(true)}>End their access…</Button> : null}
        </AlertDescription>
      </Alert>
      <ConfirmAction open={asking} onOpenChange={setAsking} title={`End the access of ${count}?`} confirmLabel="End their access" destructive busy={busy} onConfirm={() => void end()}>
        <p>{members.slice(0, NAMES_SHOWN).map((m) => m.name).join(', ')}{members.length > NAMES_SHOWN ? ` and ${members.length - NAMES_SHOWN} more` : ''}.</p>
      </ConfirmAction>
    </>
  )
}
