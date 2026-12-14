import { useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { AddDestinationButton, DestinationList } from '../components/notifications/DestinationList'
import { DestinationEditor } from '../components/notifications/DestinationEditor'
import { DESTINATIONS_PATH, fetchDestinationSettings, type Destination } from '../lib/destinations'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** Settings → Destinations: the destinations that post MUM's events outside the app. */
export const AdminSettingsDestinationsPage = () => {
  const { data, error, isLoading, mutate } = useSWR(DESTINATIONS_PATH, fetchDestinationSettings)
  // The editor shows a new destination (null) or a saved one; undefined is closed.
  // A new destination can copy a saved one.
  const [editing, setEditing] = useState<Destination | null | undefined>(undefined)
  const [copyOf, setCopyOf] = useState<Destination | null>(null)
  const [opened, setOpened] = useState(0)
  const open = (destination: Destination | null, source: Destination | null = null) => { setEditing(destination); setCopyOf(source); setOpened((n) => n + 1) }
  return (
    <div className="space-y-6">
      <PageHeader
        title="Destinations"
        description="Choose where MUM sends event notifications."
        actions={data && data.destinations.length > 0 ? <AddDestinationButton onAdd={() => open(null)} /> : undefined}
      />
      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load destinations</AlertTitle>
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
          <DestinationList settings={data} onOpen={(destination) => open(destination)} onDuplicate={(destination) => open(null, destination)} onAdd={() => open(null)} onChanged={() => mutate()} />
          {editing !== undefined ? (
            <DestinationEditor
              key={`${opened}-${editing?.revision ?? 'new'}`}
              open
              destination={editing}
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

export default AdminSettingsDestinationsPage
