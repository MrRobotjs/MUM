import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleExclamation, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { useAlerts } from '../contexts'
import { useDiscordBot } from '../hooks/useDiscordBot'
import { discordBotChanged, discordBotForm, discordBotProblem, maintenanceMistake, saveDiscordBot, type DiscordBot, type DiscordBotForm } from '../lib/discordBot'
import { appPaths } from '../router/appLinks'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'
import { DiscordBotSetup } from '../components/integrations/DiscordBotSetup'
import { DiscordBotTokenDialog } from '../components/integrations/DiscordBotToken'
import { DiscordMaintenanceCard } from '../components/integrations/DiscordMaintenanceCard'
import { DiscordRequestsCard } from '../components/integrations/DiscordRequestsCard'
import { DiscordSettingsHeader } from '../components/integrations/DiscordSettingsHeader'
import { DiscordShowsCard } from '../components/integrations/DiscordShowsCard'
import { LiveMessageCard } from '../components/integrations/LiveMessageCard'
import { StatisticsChannelsCard } from '../components/integrations/StatisticsChannelsCard'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { IconCircle } from '@/components/ui/icon-circle'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'

const BotState = ({ bot }: { bot: DiscordBot }) => {
  if (bot.state === 'connected') return <Badge variant="success"><FontAwesomeIcon icon={faCircleCheck} />Connected</Badge>
  if (bot.state === 'stopped') return <Badge variant="warning"><FontAwesomeIcon icon={faTriangleExclamation} />Stopped</Badge>
  return <Badge variant="info"><Spinner className="size-3" />Connecting…</Badge>
}

/** The Bot tab while the bot is on: one form with everything it shows. */
const DiscordBotSettingsForm = ({ bot, onChanged, refresh }: { bot: DiscordBot; onChanged: (next: DiscordBot) => void; refresh: () => Promise<unknown> }) => {
  const { success, error: showError } = useAlerts()
  const [form, setForm] = useState<DiscordBotForm>(() => discordBotForm(bot))
  const [saving, setSaving] = useState(false)
  const [changing, setChanging] = useState(false)
  const change = (next: Partial<DiscordBotForm>) => setForm((now) => ({ ...now, ...next }))
  const dirty = discordBotChanged(form, bot)
  const place = bot.live_message.channel?.discord_server_name ?? bot.statistics_channels.discord_server?.name ?? bot.requests.discord_server?.name
  const problem = bot.state === 'stopped' ? discordBotProblem(bot.problem) : null

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!dirty || saving) return
    if (form.enabled && form.live && form.channelId === '') {
      showError('Choose a channel for the live message.')
      return
    }
    if (form.enabled && form.channels.on && form.channels.discordServerId === '') {
      showError('Choose a Discord server for the statistics channels.')
      return
    }
    if (form.enabled && form.requests.on && form.requests.discordServerId === '') {
      showError('Choose a Discord server for requests.')
      return
    }
    const mistake = maintenanceMistake(form, Date.now())
    if (mistake) {
      showError(mistake)
      return
    }
    setSaving(true)
    try {
      // Without a place in Discord none of these can stay on, also not for later.
      const next = await saveDiscordBot({ ...form, live: form.live && form.channelId !== '', channels: { ...form.channels, on: form.channels.on && form.channels.discordServerId !== '' }, requests: { ...form.requests, on: form.requests.on && form.requests.discordServerId !== '' } }, bot.revision)
      success(next.enabled ? 'Discord bot saved.' : 'The Discord bot is off.')
      onChanged(next)
    } catch (err) {
      showError((err as Error).message)
      await refresh()
    } finally {
      setSaving(false)
    }
  }

  return (
    <form id="discord-bot-form" onSubmit={(event) => void submit(event)} className="space-y-6">
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <IconCircle icon={faDiscord} className="size-10" />
              <div>
                <CardTitle className="mb-1"><Label htmlFor="discord-bot" className="text-xl font-semibold">Discord Bot</Label></CardTitle>
                <CardDescription>Runs inside MUM and shows your media servers in Discord.</CardDescription>
              </div>
            </div>
            <Switch id="discord-bot" checked={form.enabled} onCheckedChange={(enabled) => change({ enabled })} />
          </div>
        </CardHeader>
        <CardContent className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0 space-y-2">
              <BotState bot={bot} />
              <p className="text-sm wrap-anywhere">{bot.bot_name ?? 'The bot'}{place && <> in <span className="font-medium">{place}</span></>}</p>
            </div>
            <Button type="button" variant="outline" size="sm" onClick={() => setChanging(true)} disabled={dirty}>Change token</Button>
          </div>
          {problem && <p role="status" className="text-sm text-status-warning">{problem}</p>}
          {!form.enabled && <p className="text-sm text-muted-foreground">Saving this turns the bot off and removes its message, channels and command from Discord. Your choices stay.</p>}
        </CardContent>
      </Card>
      {form.enabled && <>
        <LiveMessageCard bot={bot} form={form} onChange={change} />
        <StatisticsChannelsCard bot={bot} form={form} onChange={change} />
        <DiscordShowsCard servers={bot.servers} form={form} onChange={change} />
        <DiscordRequestsCard bot={bot} form={form} onChange={change} />
        <DiscordMaintenanceCard servers={bot.servers} form={form} onChange={change} />
      </>}
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(discordBotForm(bot))} formId="discord-bot-form" />
      <DiscordBotTokenDialog bot={bot} open={changing} onOpenChange={setChanging} onSaved={onChanged} />
    </form>
  )
}

/** Settings → Integrations → Discord → Bot. */
const AdminSettingsDiscordBotPage = () => {
  const { bot, error, refresh, update } = useDiscordBot()
  const changed = (next: DiscordBot) => void update(next)
  return (
    <div className="space-y-6">
      <DiscordSettingsHeader page={appPaths.discordBot} />
      {!bot && error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="size-4" />
          <AlertTitle>Couldn’t load the Discord bot</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : !bot ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading the Discord bot…</p>
      ) : bot.enabled ? (
        <DiscordBotSettingsForm key={bot.revision} bot={bot} onChanged={changed} refresh={refresh} />
      ) : (
        <DiscordBotSetup key={bot.revision} bot={bot} onChanged={changed} />
      )}
    </div>
  )
}

export default AdminSettingsDiscordBotPage
