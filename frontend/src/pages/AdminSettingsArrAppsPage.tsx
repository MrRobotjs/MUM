import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faPlus } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { AddArrAppDialog } from '../components/arrApps/AddArrAppDialog'
import { ArrAppSettingsCard } from '../components/arrApps/ArrAppSettingsCard'
import { useArrApps } from '../hooks/useArrApps'
import { useKeepSearching } from '../hooks/useKeepSearching'
import { useStuckDownloads } from '../hooks/useStuckDownloads'
import { arrAppSlug } from '../lib/arrApps'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** Settings → Arr Apps: the Arr apps MUM connects to, and adding one. */
export const AdminSettingsArrAppsPage = () => {
  const { apps, loading, error } = useArrApps()
  const { searches } = useKeepSearching()
  const { stuck } = useStuckDownloads()
  const [adding, setAdding] = useState(false)
  const sorted = [...apps].sort((a, b) => a.name.localeCompare(b.name))

  return (
    <div className="space-y-6">
      <PageHeader title="Arr Apps" description="The Arr apps MUM connects to. Requests, Keep searching and Stuck downloads all use them."
        actions={<Button onClick={() => setAdding(true)}><FontAwesomeIcon icon={faPlus} />Add app</Button>} />
      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load Arr apps</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : loading && apps.length === 0 ? (
        <div className="grid gap-4 lg:grid-cols-2">{Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="h-56 w-full rounded-xl" />)}</div>
      ) : apps.length === 0 ? (
        <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">
          No Arr apps yet. Add Radarr for movies, Sonarr for TV shows or Lidarr for music; requests, Keep searching and Stuck downloads start working once one is here.
        </div>
      ) : (
        <>
          <div className="grid gap-4 lg:grid-cols-2">
            {sorted.map((app) => (
              <ArrAppSettingsCard key={app.id} app={app} slug={arrAppSlug(apps, app)}
                search={searches.find((s) => s.app_id === app.id)} stuck={stuck.find((s) => s.app_id === app.id)} />
            ))}
          </div>
          <p className="text-sm text-muted-foreground">
            Whether an app takes requests is set in <Link to={appPaths.discoverSettings} className="font-medium underline underline-offset-4">Discover</Link>; these cards only show it.
          </p>
        </>
      )}
      <AddArrAppDialog open={adding} onOpenChange={setAdding} />
    </div>
  )
}

export default AdminSettingsArrAppsPage
