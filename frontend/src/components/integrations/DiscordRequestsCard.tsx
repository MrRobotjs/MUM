import { Link } from '@tanstack/react-router'
import { faInbox } from '@fortawesome/free-solid-svg-icons'
import { useAuth } from '../../contexts/AuthContext'
import { useDiscordBotChannels } from '../../hooks/useDiscordBot'
import { discordRequestsProblem, likelyDiscordServer, type DiscordBot, type DiscordBotForm } from '../../lib/discordBot'
import { appPaths } from '../../router/appLinks'
import { canOpenPage } from '../../router/routePaths'
import { DiscordServerSelect } from './DiscordServerSelect'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { IconCircle } from '@/components/ui/icon-circle'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

type Channel = { id: string; name: string }

/** The value of the choice that isn't a channel; a menu can't have an empty one. */
const NO_CHANNEL = 'none'

type ChannelSelectProps = { id: string; label: string; none: string; about: string; value: string; channels: Channel[]; saved: Channel | null; disabled: boolean; onChange: (id: string) => void }

const ChannelSelect = ({ id, label, none, about, value, channels, saved, disabled, onChange }: ChannelSelectProps) => (
  <div className="min-w-0 space-y-2">
    <Label htmlFor={id}>{label}</Label>
    <Select value={value || NO_CHANNEL} onValueChange={(next) => onChange(next === NO_CHANNEL ? '' : next)} disabled={disabled}>
      <SelectTrigger id={id} className="w-full"><SelectValue /></SelectTrigger>
      <SelectContent>
        <SelectItem value={NO_CHANNEL}>{none}</SelectItem>
        {saved && !channels.some((channel) => channel.id === saved.id) && <SelectItem value={saved.id}># {saved.name}</SelectItem>}
        {channels.map((channel) => <SelectItem key={channel.id} value={channel.id}># {channel.name}</SelectItem>)}
      </SelectContent>
    </Select>
    <p className="text-xs text-muted-foreground">{about}</p>
  </div>
)

type DiscordRequestsCardProps = { bot: DiscordBot; form: DiscordBotForm; onChange: (change: Partial<DiscordBotForm>) => void }

/** Requesting with /request in Discord, and reporting problems with /issue: whether it is on, where it answers and where helpers approve. */
export const DiscordRequestsCard = ({ bot, form, onChange }: DiscordRequestsCardProps) => {
  const { hasPermission } = useAuth()
  const { discordServers } = useDiscordBotChannels(bot.token_set)
  const { on, discordServerId, channelId, reviewChannelId, issues } = form.requests
  const saved = bot.requests
  const change = (next: Partial<DiscordBotForm['requests']>) => onChange({ requests: { ...form.requests, ...next } })
  const channels = discordServers?.find((server) => server.id === discordServerId)?.channels ?? []
  // A saved channel only fits the Discord server it is in.
  const here = saved.discord_server?.id === discordServerId
  const problem = on && saved.enabled ? discordRequestsProblem(saved.problem) : null
  const locked = !on || discordServerId === ''
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <IconCircle icon={faInbox} className="size-10" />
            <div>
              <CardTitle className="mb-1"><Label htmlFor="discord-requests" className="text-xl font-semibold">Requests</Label></CardTitle>
              <CardDescription>People ask for movies, shows and music with /request.</CardDescription>
            </div>
          </div>
          <Switch id="discord-requests" checked={on} onCheckedChange={(next) => change({ on: next, discordServerId: discordServerId || (next ? likelyDiscordServer(bot, discordServers) : '') })} />
        </div>
      </CardHeader>
      <CardContent className="space-y-5">
        {problem && <p role="status" className="text-sm text-status-warning">{problem}</p>}
        {on && !saved.linking_ready && (
          <p role="status" className="text-sm text-status-warning">
            People can’t link their Discord account yet, and the commands only work for linked accounts.{' '}
            {canOpenPage(appPaths.discordSettings, hasPermission)
              ? <Link to={appPaths.discordSettings} className="font-medium underline underline-offset-4">Set up Discord sign-in</Link>
              : 'Someone with the Integrations and Destinations permission has to set up Discord sign-in first.'}
          </p>
        )}
        <DiscordServerSelect id="discord-requests-server" value={discordServerId} servers={discordServers} saved={saved.discord_server} on={on}
          onChange={(id) => change({ discordServerId: id, channelId: '', reviewChannelId: '' })} />
        <div className="grid gap-5 md:grid-cols-2">
          <ChannelSelect id="discord-requests-channel" label="Where people can request" none="Any channel" about="The commands answer only here, and only the person who asked sees it."
            value={channelId} channels={channels.filter((channel) => channel.id !== reviewChannelId)} saved={here && saved.channel?.id === channelId ? saved.channel : null} disabled={locked} onChange={(id) => change({ channelId: id })} />
          <ChannelSelect id="discord-requests-review" label="Where helpers approve" none="Nowhere, only in MUM" about="Use a channel only your helpers can see. It shows who asked for what."
            value={reviewChannelId} channels={channels.filter((channel) => channel.id !== channelId)} saved={here && saved.review_channel?.id === reviewChannelId ? saved.review_channel : null} disabled={locked} onChange={(id) => change({ reviewChannelId: id })} />
        </div>
        <div className="flex items-center justify-between gap-4">
          <div className="space-y-1">
            <Label htmlFor="discord-issues">Report problems</Label>
            <p id="discord-issues-about" className="text-xs text-muted-foreground">People with Report Issues can use /issue for a title on your media servers. It becomes an issue in MUM.</p>
          </div>
          <Switch id="discord-issues" aria-describedby="discord-issues-about" checked={issues} disabled={!on} onCheckedChange={(next) => change({ issues: next })} />
        </div>
        <p className="text-xs text-muted-foreground">People need a linked Discord account. Their MUM permissions and request limits apply, and only people with Review Requests can approve.</p>
      </CardContent>
    </Card>
  )
}
