import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { DiscordAgentCard } from '../components/notifications/DiscordAgentCard'
import { NOTIFICATION_AGENTS_PATH, fetchNotificationAgents } from '../lib/notificationAgents'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** Settings → Notifications: the places MUM posts request notices besides its own inbox. */
export const AdminSettingsNotificationsPage = () => {
  const { data, error, isLoading, mutate } = useSWR(NOTIFICATION_AGENTS_PATH, fetchNotificationAgents)
  return (
    <div className="space-y-6">
      <PageHeader title="Notifications" description="Post request notices outside MUM, such as to a Discord channel." />
      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load notification settings</AlertTitle>
          <AlertDescription className="flex flex-wrap items-center gap-3">
            {(error as Error).message}
            <Button type="button" variant="outline" size="sm" onClick={() => void mutate()}>Refresh</Button>
          </AlertDescription>
        </Alert>
      ) : (
        <div className="grid gap-4 xl:grid-cols-2">
          {isLoading || !data ? (
            <div className="space-y-4 rounded-xl border bg-surface p-6 shadow-sm">
              <div className="flex items-center gap-3">
                <Skeleton className="size-10 rounded-full" />
                <div className="space-y-2">
                  <Skeleton className="h-5 w-32" />
                  <Skeleton className="h-4 w-40" />
                </div>
              </div>
              <Skeleton className="h-48 w-full rounded-lg" />
            </div>
          ) : (
            <DiscordAgentCard key={data.discord.revision} agent={data.discord} publicAddress={data.publicAddress} onSaved={() => mutate()} />
          )}
        </div>
      )}
    </div>
  )
}

export default AdminSettingsNotificationsPage
