import { Link, Navigate, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faGear } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ArrAppActivity } from '../components/arrApps/ArrAppActivity'
import { ArrAppHelp } from '../components/arrApps/ArrAppHelp'
import { ArrMark } from '../components/arrApps/ArrMark'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ArrAppStatusLine } from '../components/arrApps/ArrAppStatusLine'
import { useAuth } from '../contexts/AuthContext'
import { useArrApps } from '../hooks/useArrApps'
import { arrAppSlug, findArrApp } from '../lib/arrApps'
import { appLinks } from '../router/appLinks'
import { HOME_PATH } from '../router/routePaths'

/** One Arr app: its health, what needs attention, what it removed and searched for lately. Administrators only. */
export const ArrAppPage = () => {
  const { isAdministrator } = useAuth()
  const { appId } = useParams({ strict: false }) as { appId?: string }
  const { apps, loading, error } = useArrApps(isAdministrator)
  if (!isAdministrator) return <Navigate to={HOME_PATH} replace />
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading) return <Skeleton className="h-28 w-full rounded-xl" />
  const app = appId ? findArrApp(apps, appId) : undefined
  if (!app) return <Alert><AlertDescription>This Arr app wasn't found. It may have been renamed or removed.</AlertDescription></Alert>
  return (
    <div className="space-y-6">
      <PageHeader
        title={app.name}
        icon={<ArrMark kind={app.kind} className="size-9" />}
        description={<ArrAppStatusLine app={app} />}
        actions={
          <>
            <ArrAppHelp app={app} />
            <Button variant="outline" size="icon" asChild>
              <Link {...appLinks.arrAppSettings(arrAppSlug(apps, app))} aria-label={`${app.name} settings`}><FontAwesomeIcon icon={faGear} /></Link>
            </Button>
          </>
        }
      />
      <ArrAppActivity app={app} />
    </div>
  )
}

export default ArrAppPage
