import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { CardActions } from '@/components/common/CardActions'
import { InfoButton } from '@/components/common/InfoButton'
import { SettingIcon } from '../users/AccountSettings'
import { useAlerts } from '../../contexts'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { cn } from '@/lib/utils'
import {
  CHANNEL_EVENTS, CHANNEL_EVENT_LABELS, discordAgentChanged, discordAgentForm, saveDiscordAgent, testDiscordAgent, validWebhook,
  type DiscordAgent, type DiscordAgentForm,
} from '../../lib/notificationAgents'

/**
 * Discord on Settings → Notifications: posts request notices to one Discord
 * channel through the channel's webhook. The card saves on its own.
 */
export function DiscordAgentCard({ agent, publicAddress, onSaved }: { agent: DiscordAgent; publicAddress: boolean; onSaved: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const { formatRelative } = useAccountDisplay()
  const { requests } = useDiscoverFeature()
  const [form, setForm] = useState<DiscordAgentForm>(() => discordAgentForm(agent))
  const [busy, setBusy] = useState<'save' | 'test' | null>(null)
  const webhookProblem = form.webhookUrl.trim() !== '' && !validWebhook(form.webhookUrl)
  const changed = discordAgentChanged(form, agent)
  const canTest = !webhookProblem && (agent.hasWebhook || form.webhookUrl.trim() !== '')
  const needsWebhook = form.enabled && !agent.hasWebhook && form.webhookUrl.trim() === ''

  const toggleEvent = (event: (typeof CHANNEL_EVENTS)[number], on: boolean) =>
    setForm((prev) => ({ ...prev, events: on ? [...prev.events, event] : prev.events.filter((e) => e !== event) }))

  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (busy || !changed || webhookProblem || needsWebhook) return
    setBusy('save')
    try {
      await saveDiscordAgent(form, agent.revision)
      await onSaved()
      success('Discord notifications saved.')
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const test = async () => {
    if (busy || !canTest) return
    setBusy('test')
    try {
      await testDiscordAgent(form)
      success('Test message sent. Check the Discord channel.')
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const status = !agent.hasWebhook ? 'Not set up' : agent.enabled ? 'Posting to a channel' : 'Off'
  return (
    <Card>
      <form onSubmit={(e) => void save(e)} className="flex flex-col gap-6">
        <CardHeader>
          <div className="flex items-start justify-between gap-4">
            <div className="flex min-w-0 items-center gap-3">
              <SettingIcon className="bg-indigo-500/10 text-indigo-500"><FontAwesomeIcon icon={faDiscord} /></SettingIcon>
              <div className="min-w-0">
                <h2 className="flex items-center gap-1 text-lg font-semibold">
                  Discord
                  <InfoButton title="Discord channel">
                    <p>MUM posts request notices to one Discord channel through a webhook. In Discord, open the channel’s settings, go to Integrations → Webhooks, create a webhook and copy its URL.</p>
                    <p>Anyone with the webhook URL can post to the channel, so MUM never shows it again after it’s saved.</p>
                  </InfoButton>
                </h2>
                <p className="truncate text-sm text-muted-foreground">{status}</p>
              </div>
            </div>
            <Switch aria-label="Post request notices to Discord" checked={form.enabled} onCheckedChange={(enabled) => setForm((prev) => ({ ...prev, enabled }))} disabled={busy !== null} />
          </div>
        </CardHeader>
        <CardContent className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="discord-webhook">Webhook URL</Label>
            <Input
              id="discord-webhook"
              type="password"
              autoComplete="off"
              spellCheck={false}
              placeholder={agent.hasWebhook ? 'Saved; paste a new URL to replace it' : 'https://discord.com/api/webhooks/…'}
              value={form.webhookUrl}
              onChange={(e) => setForm((prev) => ({ ...prev, webhookUrl: e.target.value }))}
              aria-invalid={webhookProblem || needsWebhook}
            />
            {webhookProblem ? <p className="text-sm text-destructive">This isn’t a Discord webhook URL.</p>
              : needsWebhook ? <p className="text-sm text-destructive">Add a webhook URL to turn this on.</p> : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor="discord-username">Name in Discord</Label>
            <Input id="discord-username" maxLength={80} placeholder="The webhook’s own name" value={form.username} onChange={(e) => setForm((prev) => ({ ...prev, username: e.target.value }))} />
          </div>
          <fieldset className="space-y-3">
            <legend className="mb-3 text-sm font-medium">Post when</legend>
            {!requests ? <p className="text-sm text-muted-foreground">Turn on requests in Settings → Discover to use these.</p> : null}
            {CHANNEL_EVENTS.map((event) => (
              <div key={event} className="flex items-start gap-3">
                <Checkbox id={`discord-event-${event}`} checked={form.events.includes(event)} disabled={!requests} onCheckedChange={(on) => toggleEvent(event, on === true)} className="mt-0.5" />
                <div className={cn('space-y-0.5', !requests && 'opacity-60')}>
                  <Label htmlFor={`discord-event-${event}`}>{CHANNEL_EVENT_LABELS[event].label}</Label>
                  <p className="text-sm text-muted-foreground">{CHANNEL_EVENT_LABELS[event].hint}</p>
                </div>
              </div>
            ))}
          </fieldset>
          {!publicAddress ? <p className="text-sm text-muted-foreground">Set MUM’s public address in General settings to link each message to MUM.</p> : null}
          {agent.lastDelivery ? (
            <p className={cn('text-sm', agent.lastDelivery.ok ? 'text-muted-foreground' : 'text-destructive')}>
              Last message: {agent.lastDelivery.text}{agent.lastDeliveryAt ? ` · ${formatRelative(agent.lastDeliveryAt)}` : ''}
              {agent.queued > 0 ? ` · ${agent.queued} waiting` : ''}
            </p>
          ) : null}
          <CardActions>
            <Button type="button" variant="outline" onClick={() => void test()} disabled={busy !== null || !canTest}>{busy === 'test' ? 'Sending…' : 'Send test'}</Button>
            <Button type="submit" disabled={busy !== null || !changed || webhookProblem || needsWebhook}>{busy === 'save' ? 'Saving…' : 'Save'}</Button>
          </CardActions>
        </CardContent>
      </form>
    </Card>
  )
}
