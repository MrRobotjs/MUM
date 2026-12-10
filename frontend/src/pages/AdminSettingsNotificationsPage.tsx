import { useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { AddAgentButton, NotificationAgentList } from '../components/notifications/NotificationAgentList'
import { NotificationAgentEditor } from '../components/notifications/NotificationAgentEditor'
import { NOTIFICATION_AGENTS_PATH, fetchNotificationSettings, type NotificationAgent } from '../lib/notificationAgents'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** Settings → Notifications: the agents that post MUM's events outside the app. */
export const AdminSettingsNotificationsPage = () => {
  const { data, error, isLoading, mutate } = useSWR(NOTIFICATION_AGENTS_PATH, fetchNotificationSettings)
  // The editor shows a new agent (null) or a saved one; undefined is closed.
  // A new agent can copy a saved one.
  const [editing, setEditing] = useState<NotificationAgent | null | undefined>(undefined)
  const [copyOf, setCopyOf] = useState<NotificationAgent | null>(null)
  const [opened, setOpened] = useState(0)
  const open = (agent: NotificationAgent | null, source: NotificationAgent | null = null) => { setEditing(agent); setCopyOf(source); setOpened((n) => n + 1) }
  return (
    <div className="space-y-6">
      <PageHeader
        title="Notifications"
        description="Post playback, server, request and invitation events outside MUM, such as to a Discord channel."
        actions={data && data.agents.length > 0 ? <AddAgentButton onAdd={() => open(null)} /> : undefined}
      />
      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load notification settings</AlertTitle>
          <AlertDescription className="flex flex-wrap items-center gap-3">
            {(error as Error).message}
            <Button type="button" variant="outline" size="sm" onClick={() => void mutate()}>Refresh</Button>
          </AlertDescription>
        </Alert>
      ) : isLoading || !data ? (
        <div className="divide-y rounded-lg border bg-surface">
          {[0, 1].map((row) => (
            <div key={row} className="flex items-center gap-4 p-4">
              <Skeleton className="size-10 rounded-full" />
              <div className="flex-1 space-y-2">
                <Skeleton className="h-5 w-40" />
                <Skeleton className="h-4 w-56" />
              </div>
              <Skeleton className="h-5 w-9 rounded-full" />
            </div>
          ))}
        </div>
      ) : (
        <>
          <NotificationAgentList settings={data} onOpen={(agent) => open(agent)} onDuplicate={(agent) => open(null, agent)} onAdd={() => open(null)} onChanged={() => mutate()} />
          {editing !== undefined ? (
            <NotificationAgentEditor
              key={`${opened}-${editing?.revision ?? 'new'}`}
              open
              agent={editing}
              source={copyOf}
              settings={data}
              onClose={() => setEditing(undefined)}
              onSaved={() => mutate()}
            />
          ) : null}
        </>
      )}
    </div>
  )
}

export default AdminSettingsNotificationsPage
