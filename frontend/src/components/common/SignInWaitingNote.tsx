import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useAuth } from '../../contexts/AuthContext'
import { useAlerts } from '../../contexts'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/**
 * Shown while a media server or the Discord application waits for an
 * administrator, because someone else added or changed it. Administrators
 * allow it here; everyone else reads why nobody can sign in with it.
 */
export const SignInWaitingNote = ({ title, reason, allow, disabled = false }: {
  title: string
  /** What an administrator checks before allowing it. */
  reason: string
  allow: () => Promise<unknown>
  disabled?: boolean
}) => {
  const { isAdministrator } = useAuth()
  const { error: showError } = useAlerts()
  const [allowing, setAllowing] = useState(false)
  const handleAllow = async () => {
    setAllowing(true)
    try {
      await allow()
    } catch (err) {
      showError(`Couldn’t allow sign-in: ${(err as Error).message}`)
    } finally {
      setAllowing(false)
    }
  }
  return (
    <Alert variant="warning">
      <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>
        <p>{isAdministrator ? reason : 'An administrator has to allow it first.'}</p>
        {isAdministrator && (
          <Button type="button" size="sm" variant="outline" className="mt-2" disabled={disabled || allowing} onClick={() => void handleAllow()}>
            {allowing && <Spinner className="size-4" />}Allow sign-in
          </Button>
        )}
      </AlertDescription>
    </Alert>
  )
}
