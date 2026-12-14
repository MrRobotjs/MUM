import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { faBell, faClone, faEllipsis, faPen, faPlus, faTrash } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Switch } from '@/components/ui/switch'
import { ConfirmAction, SettingIcon } from '../users/AccountSettings'
import { useAlerts } from '../../contexts'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { cn } from '@/lib/utils'
import { deleteDestination, setDestinationEnabled, triggerSummary, type Destination, type DestinationSettings } from '../../lib/destinations'

/** The Add destination button: asks which kind of destination (only Discord for now). */
export function AddDestinationButton({ onAdd }: { onAdd: () => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button"><FontAwesomeIcon icon={faPlus} />Add destination</Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={onAdd}><FontAwesomeIcon icon={faDiscord} className="text-indigo-500" />Discord</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/**
 * The destinations on Settings → Destinations. A row's switch applies at once;
 * the rest of the row opens the destination's editor, and its menu edits,
 * duplicates or deletes it.
 */
export function DestinationList({ settings, onOpen, onDuplicate, onAdd, onChanged }: {
  settings: DestinationSettings
  onOpen: (destination: Destination) => void
  onDuplicate: (destination: Destination) => void
  onAdd: () => void
  onChanged: () => Promise<unknown>
}) {
  const { success, error: showError } = useAlerts()
  const { formatRelative } = useAccountDisplay()
  const [busy, setBusy] = useState<number | null>(null)
  const [deleting, setDeleting] = useState<Destination | null>(null)

  const remove = async () => {
    if (!deleting || busy !== null) return
    const destination = deleting
    setBusy(destination.id)
    try {
      await deleteDestination(destination)
      await onChanged()
      success(`${destination.name} deleted.`)
      setDeleting(null)
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const toggle = async (destination: Destination, enabled: boolean) => {
    if (busy !== null) return
    setBusy(destination.id)
    try {
      await setDestinationEnabled(destination, enabled)
      await onChanged()
      success(enabled ? `${destination.name} is on.` : `${destination.name} is off.`)
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  if (settings.destinations.length === 0) {
    return (
      <Card>
        <CardContent className="flex flex-col items-center gap-3 py-10 text-center">
          <SettingIcon className="bg-primary/10 text-primary"><FontAwesomeIcon icon={faBell} /></SettingIcon>
          <div className="space-y-1">
            <p className="font-medium">No destinations yet</p>
            <p className="text-sm text-muted-foreground">Add one to post playback, server, request and invitation events to a Discord channel.</p>
          </div>
          <AddDestinationButton onAdd={onAdd} />
        </CardContent>
      </Card>
    )
  }

  return (
    <>
      <ul className="divide-y rounded-lg border bg-surface">
        {settings.destinations.map((destination) => (
          <li key={destination.id} className="flex items-center gap-3 p-3 sm:gap-4 sm:p-4">
            <button
              type="button"
              onClick={() => onOpen(destination)}
              className="flex min-w-0 flex-1 items-center gap-3 rounded-md text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:gap-4"
              aria-label={`Edit ${destination.name}`}
            >
              <SettingIcon className="bg-indigo-500/10 text-indigo-500"><FontAwesomeIcon icon={faDiscord} /></SettingIcon>
              <span className="min-w-0 flex-1 space-y-0.5">
                <span className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
                  <span className="truncate font-medium">{destination.name}</span>
                  <span className="truncate text-sm text-muted-foreground">{triggerSummary(destination, settings.triggers)}</span>
                </span>
                {!destination.hasWebhook ? (
                  <span className="block text-sm text-destructive">No webhook saved</span>
                ) : destination.lastDelivery ? (
                  <span className={cn('block truncate text-sm', destination.lastDelivery.ok ? 'text-muted-foreground' : 'text-destructive')}>
                    Last message: {destination.lastDelivery.text}{destination.lastDeliveryAt ? ` · ${formatRelative(destination.lastDeliveryAt)}` : ''}
                    {destination.queued > 0 ? ` · ${destination.queued} waiting` : ''}
                  </span>
                ) : null}
              </span>
            </button>
            <Switch
              aria-label={`${destination.name} on`}
              checked={destination.enabled}
              disabled={busy !== null || (!destination.enabled && !destination.hasWebhook)}
              onCheckedChange={(enabled) => void toggle(destination, enabled)}
            />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button type="button" variant="ghost" size="icon" aria-label={`More for ${destination.name}`} disabled={busy !== null}><FontAwesomeIcon icon={faEllipsis} /></Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => onOpen(destination)}><FontAwesomeIcon icon={faPen} />Edit</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => onDuplicate(destination)}><FontAwesomeIcon icon={faClone} />Duplicate</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(destination)}><FontAwesomeIcon icon={faTrash} />Delete</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </li>
        ))}
      </ul>
      <ConfirmAction open={deleting !== null} onOpenChange={(value) => { if (!value && busy === null) setDeleting(null) }} title={`Delete ${deleting?.name ?? 'destination'}?`}
        confirmLabel={busy !== null ? 'Deleting…' : 'Delete destination'} busy={busy !== null} destructive onConfirm={() => void remove()}>
        <p>The destination and any messages still waiting to be sent are removed. Discord keeps the messages already posted.</p>
      </ConfirmAction>
    </>
  )
}
