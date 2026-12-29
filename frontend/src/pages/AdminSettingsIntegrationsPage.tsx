import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useDiscordSettings } from '../hooks/useSettings'
import { useDiscordBot } from '../hooks/useDiscordBot'
import { PageHeader } from '../components'
import { DiscordIntegrationCard } from '../components/integrations/DiscordIntegrationCard'
import { useAuth } from '../contexts/AuthContext'
import { useTMDBSettings } from '../hooks/useTMDBSettings'
import { TMDBIntegrationCard } from '../components/integrations/TMDBIntegrationCard'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'

/** Settings → Integrations: the outside services MUM connects to, one card each, for whoever can set it up. */
export const AdminSettingsIntegrationsPage = () => {
  const { hasPermission } = useAuth()
  const canDiscord = hasPermission('integrations_destinations'), canBot = hasPermission('discord_bot'), canTMDB = hasPermission('discover_settings')
  const { settings, error } = useDiscordSettings(canDiscord)
  const { bot, error: botError } = useDiscordBot(canBot)
  const tmdb = useTMDBSettings(canTMDB)
  const failed = error ?? botError ?? tmdb.error
  return (
    <div className="space-y-6">
      <PageHeader title="Integrations" description="Services MUM connects to besides your media servers." />
      {failed ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load integrations</AlertTitle>
          <AlertDescription>{(failed as Error).message}</AlertDescription>
        </Alert>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {(canDiscord && !settings) || (canBot && !bot) || (canTMDB && !tmdb.settings) ? (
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
              {(settings || bot) && <DiscordIntegrationCard settings={settings} bot={bot} />}
              {tmdb.settings && <TMDBIntegrationCard settings={tmdb.settings} onChanged={() => void tmdb.refresh()} />}
            </>
          )}
        </div>
      )}
    </div>
  )
}

export default AdminSettingsIntegrationsPage
