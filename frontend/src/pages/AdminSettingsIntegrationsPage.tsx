import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useDiscordSettings } from '../hooks/useSettings'
import { PageHeader } from '../components'
import { DiscordIntegrationCard } from '../components/integrations/DiscordIntegrationCard'
import { ArrIntegrationCard } from '../components/integrations/ArrIntegrationCard'
import { useArrServers } from '../hooks/useArrServers'
import { useTMDBSettings } from '../hooks/useTMDBSettings'
import { TMDBIntegrationCard } from '../components/integrations/TMDBIntegrationCard'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'

/** Settings → Integrations: the outside services MUM connects to, one card each. */
export const AdminSettingsIntegrationsPage = () => {
  const { settings, loading, error } = useDiscordSettings()
  const arr = useArrServers()
  const tmdb = useTMDBSettings()
  return (
    <div className="space-y-6">
      <PageHeader title="Integrations" description="Services MUM connects to besides your media servers." />
      {error || arr.error || tmdb.error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load integrations</AlertTitle>
          <AlertDescription>{((error ?? arr.error ?? tmdb.error) as Error).message}</AlertDescription>
        </Alert>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {loading || !settings || arr.loading || !tmdb.settings ? (
            <div className="h-full space-y-4 rounded-xl border bg-surface p-6 shadow-sm">
              <div className="flex items-center gap-3">
                <Skeleton className="size-10 rounded-full" />
                <div className="space-y-2">
                  <Skeleton className="h-5 w-32" />
                  <Skeleton className="h-4 w-40" />
                </div>
              </div>
              <Skeleton className="h-40 w-full rounded-lg" />
              <Skeleton className="h-9 w-32" />
            </div>
          ) : (
            <>
              <DiscordIntegrationCard settings={settings} />
              <ArrIntegrationCard kind="radarr" servers={arr.servers} />
              <ArrIntegrationCard kind="sonarr" servers={arr.servers} />
              <TMDBIntegrationCard settings={tmdb.settings} onChanged={() => void tmdb.refresh()} />
            </>
          )}
        </div>
      )}
    </div>
  )
}

export default AdminSettingsIntegrationsPage
