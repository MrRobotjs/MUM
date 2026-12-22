import { Navigate, useParams } from '@tanstack/react-router'
import { PageHeader } from '../components'
import { InfoButton } from '../components/common/InfoButton'
import { StuckDownloadsList } from '../components/discover/StuckDownloadsList'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '../contexts/AuthContext'
import { useArrServers } from '../hooks/useArrServers'
import { ARR_APPS, findArrApp } from '../lib/arrServers'
import { HOME_PATH } from '../router/routePaths'

/** One Arr app: what it is stuck on and what it removed lately. Administrators only. */
export const ArrAppPage = () => {
  const { isAdministrator } = useAuth()
  const { appId } = useParams({ strict: false }) as { appId?: string }
  const { servers, loading, error } = useArrServers(isAdministrator)
  if (!isAdministrator) return <Navigate to={HOME_PATH} replace />
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading) return <Skeleton className="h-28 w-full rounded-xl" />
  const app = appId ? findArrApp(servers, appId) : undefined
  if (!app) return <Alert><AlertDescription>This Arr app wasn't found. It may have been renamed or removed.</AlertDescription></Alert>
  return (
    <div className="space-y-6">
      <PageHeader
        title={app.name}
        description={`Downloads ${app.name} is stuck on, and what it removed lately.`}
        info={
          <InfoButton title="Reading the posters" label="About the bars under the posters">
            <p>Every check looks at each download in {ARR_APPS[app.kind].name}'s queue. The bar under a poster counts the checks in a row that download made no progress.</p>
            <p>When the bar is full, the download is removed and, if the app is set to search again, a new copy is looked for. An app in a dry run only lists it.</p>
            <p><strong>Import failed</strong> downloads finished but couldn't be imported. They fill a bar only when the app is set to remove failed imports; otherwise they show <strong>Listed only</strong>.</p>
          </InfoButton>
        }
      />
      <StuckDownloadsList app={app} />
    </div>
  )
}

export default ArrAppPage
