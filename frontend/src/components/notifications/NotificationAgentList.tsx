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
import { deleteAgent, setAgentEnabled, triggerSummary, type NotificationAgent, type NotificationSettings } from '../../lib/notificationAgents'

/** The Add Agent button: asks which kind of agent (only Discord for now). */
export function AddAgentButton({ onAdd }: { onAdd: () => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button"><FontAwesomeIcon icon={faPlus} />Add Agent</Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={onAdd}><FontAwesomeIcon icon={faDiscord} className="text-indigo-500" />Discord</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/**
 * The agents on Settings → Notifications. A row's switch applies at once;
 * the rest of the row opens the agent's editor, and its menu edits,
 * duplicates or deletes it.
 */
export function NotificationAgentList({ settings, onOpen, onDuplicate, onAdd, onChanged }: {
  settings: NotificationSettings
  onOpen: (agent: NotificationAgent) => void
  onDuplicate: (agent: NotificationAgent) => void
  onAdd: () => void
  onChanged: () => Promise<unknown>
}) {
  const { success, error: showError } = useAlerts()
  const { formatRelative } = useAccountDisplay()
  const [busy, setBusy] = useState<number | null>(null)
  const [deleting, setDeleting] = useState<NotificationAgent | null>(null)

  const remove = async () => {
    if (!deleting || busy !== null) return
    const agent = deleting
    setBusy(agent.id)
    try {
      await deleteAgent(agent)
      await onChanged()
      success(`${agent.name} deleted.`)
      setDeleting(null)
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const toggle = async (agent: NotificationAgent, enabled: boolean) => {
    if (busy !== null) return
    setBusy(agent.id)
    try {
      await setAgentEnabled(agent, enabled)
      await onChanged()
      success(enabled ? `${agent.name} is on.` : `${agent.name} is off.`)
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  if (settings.agents.length === 0) {
    return (
      <Card>
        <CardContent className="flex flex-col items-center gap-3 py-10 text-center">
          <SettingIcon className="bg-primary/10 text-primary"><FontAwesomeIcon icon={faBell} /></SettingIcon>
          <div className="space-y-1">
            <p className="font-medium">No notification agents yet</p>
            <p className="text-sm text-muted-foreground">Add one to post playback, server, request and invitation events to a Discord channel.</p>
          </div>
          <AddAgentButton onAdd={onAdd} />
        </CardContent>
      </Card>
    )
  }

  return (
    <>
      <ul className="divide-y rounded-lg border bg-surface">
        {settings.agents.map((agent) => (
          <li key={agent.id} className="flex items-center gap-3 p-3 sm:gap-4 sm:p-4">
            <button
              type="button"
              onClick={() => onOpen(agent)}
              className="flex min-w-0 flex-1 items-center gap-3 rounded-md text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:gap-4"
              aria-label={`Edit ${agent.name}`}
            >
              <SettingIcon className="bg-indigo-500/10 text-indigo-500"><FontAwesomeIcon icon={faDiscord} /></SettingIcon>
              <span className="min-w-0 flex-1 space-y-0.5">
                <span className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
                  <span className="truncate font-medium">{agent.name}</span>
                  <span className="truncate text-sm text-muted-foreground">{triggerSummary(agent, settings.triggers)}</span>
                </span>
                {!agent.hasWebhook ? (
                  <span className="block text-sm text-destructive">No webhook saved</span>
                ) : agent.lastDelivery ? (
                  <span className={cn('block truncate text-sm', agent.lastDelivery.ok ? 'text-muted-foreground' : 'text-destructive')}>
                    Last message: {agent.lastDelivery.text}{agent.lastDeliveryAt ? ` · ${formatRelative(agent.lastDeliveryAt)}` : ''}
                    {agent.queued > 0 ? ` · ${agent.queued} waiting` : ''}
                  </span>
                ) : null}
              </span>
            </button>
            <Switch
              aria-label={`${agent.name} on`}
              checked={agent.enabled}
              disabled={busy !== null || (!agent.enabled && !agent.hasWebhook)}
              onCheckedChange={(enabled) => void toggle(agent, enabled)}
            />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button type="button" variant="ghost" size="icon" aria-label={`More for ${agent.name}`} disabled={busy !== null}><FontAwesomeIcon icon={faEllipsis} /></Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => onOpen(agent)}><FontAwesomeIcon icon={faPen} />Edit</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => onDuplicate(agent)}><FontAwesomeIcon icon={faClone} />Duplicate</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(agent)}><FontAwesomeIcon icon={faTrash} />Delete</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </li>
        ))}
      </ul>
      <ConfirmAction open={deleting !== null} onOpenChange={(value) => { if (!value && busy === null) setDeleting(null) }} title={`Delete ${deleting?.name ?? 'agent'}?`}
        confirmLabel={busy !== null ? 'Deleting…' : 'Delete agent'} busy={busy !== null} destructive onConfirm={() => void remove()}>
        <p>The agent and any messages still waiting to be sent are removed. Discord keeps the messages already posted.</p>
      </ConfirmAction>
    </>
  )
}
