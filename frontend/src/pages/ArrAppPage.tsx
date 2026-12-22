import { Link, Navigate, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpRightFromSquare, faGear } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { InfoButton } from '../components/common/InfoButton'
import { ArrAppActivity } from '../components/arrApps/ArrAppActivity'
import { ArrMark } from '../components/discover/RequestServers'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '../contexts/AuthContext'
import { useArrServers } from '../hooks/useArrServers'
import { useAccountDisplay } from '../hooks/useAccountDisplay'
import { fetchIntegrationHealth, useDashboardData } from '../lib/dashboard'
import { ARR_APPS, ARR_HEALTH, arrOpenURL, findArrApp } from '../lib/arrServers'
import { appLinks } from '../router/appLinks'
import { HOME_PATH } from '../router/routePaths'
import { cn } from '@/lib/utils'

/** One Arr app: its health, what needs attention, what it removed and searched for lately. Administrators only. */
export const ArrAppPage = () => {
  const { isAdministrator } = useAuth()
  const { appId } = useParams({ strict: false }) as { appId?: string }
  const { servers, loading, error } = useArrServers(isAdministrator)
  const { data: healthRows } = useDashboardData('dashboard:integration-health', () => fetchIntegrationHealth(), 30_000)
  const { formatTimestamp } = useAccountDisplay()
  if (!isAdministrator) return <Navigate to={HOME_PATH} replace />
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading) return <Skeleton className="h-28 w-full rounded-xl" />
  const app = appId ? findArrApp(servers, appId) : undefined
  if (!app) return <Alert><AlertDescription>This Arr app wasn't found. It may have been renamed or removed.</AlertDescription></Alert>
  const health = healthRows?.find((row) => row.id === app.id)
  const status = ARR_HEALTH[health?.status ?? 'unchecked']
  const version = app.version ? `v${app.version}` : ''
  return (
    <div className="space-y-6">
      <PageHeader
        title={app.name}
        icon={<ArrMark kind={app.kind} className="size-9" />}
        description={
          <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
            <span>{ARR_APPS[app.kind].name}</span>
            <span aria-hidden="true">·</span>
            <span className={cn('inline-flex items-center gap-1.5', status.className)} title={health?.checked_at ? `Last checked ${formatTimestamp(health.checked_at)}` : undefined}><span aria-hidden="true" className="size-2 rounded-full bg-current" />{status.label}</span>
            {version ? <><span aria-hidden="true">·</span><span>{version}</span></> : null}
          </p>
        }
        info={
          <InfoButton title="Reading the posters" label="About the bars under the posters">
            <p>Every check looks at each download in {ARR_APPS[app.kind].name}'s queue. The bar under a poster counts the checks in a row that download made no progress.</p>
            <p>When the bar is full, the download is removed and, if the app is set to search again, a new copy is looked for. An app in a dry run only lists it.</p>
            <p><strong>Import failed</strong> downloads finished but couldn't be imported. They fill a bar only when the app is set to remove failed imports; otherwise they show <strong>Listed only</strong>.</p>
          </InfoButton>
        }
        actions={
          <>
            <Button variant="outline" asChild>
              <a href={arrOpenURL(app)} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faArrowUpRightFromSquare} />Open {ARR_APPS[app.kind].name}</a>
            </Button>
            <Button variant="outline" size="icon" asChild>
              <Link {...appLinks.arrServers(app.kind)} aria-label={`${app.name} settings`}><FontAwesomeIcon icon={faGear} /></Link>
            </Button>
          </>
        }
      />
      <ArrAppActivity app={app} />
    </div>
  )
}

export default ArrAppPage
