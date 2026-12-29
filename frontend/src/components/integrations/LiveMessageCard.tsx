import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowsRotate, faMessage, faPlus } from '@fortawesome/free-solid-svg-icons'
import { useDiscordBotChannels } from '../../hooks/useDiscordBot'
import { liveMessageProblem, type DiscordBot, type DiscordBotForm } from '../../lib/discordBot'
import { SwitchRow } from '../common/SwitchRow'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { IconCircle } from '@/components/ui/icon-circle'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'

type LiveMessageCardProps = { bot: DiscordBot; form: DiscordBotForm; onChange: (change: Partial<DiscordBotForm>) => void }

/** The message MUM keeps up to date: whether it is on, its channel and whether it names people. */
export const LiveMessageCard = ({ bot, form, onChange }: LiveMessageCardProps) => {
  const { discordServers, error, checking, check } = useDiscordBotChannels(bot.token_set)
  const saved = bot.live_message.channel
  // The saved channel stays in the list while Discord can't be asked, or when
  // the bot can't see it any more.
  const listed = discordServers?.filter((server) => server.channels.length > 0) ?? []
  const missing = saved && !listed.some((server) => server.channels.some((channel) => channel.id === saved.id))
  const problem = form.live && bot.live_message.enabled ? liveMessageProblem(bot.live_message.problem) : null
  const nowhere = discordServers !== null && listed.length === 0
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <IconCircle icon={faMessage} className="size-10" />
            <div>
              <CardTitle className="mb-1"><Label htmlFor="live-message" className="text-xl font-semibold">Live Message</Label></CardTitle>
              <CardDescription>One message that keeps itself up to date.</CardDescription>
            </div>
          </div>
          <Switch id="live-message" checked={form.live} onCheckedChange={(live) => onChange({ live })} />
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {problem && <p role="status" className="text-sm text-status-warning">{problem}</p>}
        <div className="space-y-2">
          <Label htmlFor="live-message-channel">Channel</Label>
          <div className="flex gap-2">
            <Select value={form.channelId} onValueChange={(channelId) => onChange({ channelId })} disabled={!form.live}>
              <SelectTrigger id="live-message-channel" className="min-w-0 flex-1"><SelectValue placeholder="Choose a channel" /></SelectTrigger>
              <SelectContent>
                {missing && <SelectItem value={saved.id}># {saved.name}</SelectItem>}
                {listed.map((server) => (
                  <SelectGroup key={server.id}>
                    <SelectLabel>{server.name}</SelectLabel>
                    {server.channels.map((channel) => <SelectItem key={channel.id} value={channel.id}># {channel.name}</SelectItem>)}
                  </SelectGroup>
                ))}
              </SelectContent>
            </Select>
            <Button type="button" variant="outline" size="icon" aria-label="Read the channels again" title="Read the channels again" onClick={() => void check()} disabled={checking}>
              {checking ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faArrowsRotate} />}
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">MUM posts one message here and edits it once a minute.</p>
          {error && <p role="status" className="text-sm text-destructive">Couldn’t read the channels: {(error as Error).message}</p>}
          {form.live && form.channelId === '' && !nowhere && !error && <p className="text-xs text-status-warning">Choose a channel before saving.</p>}
          {nowhere && (
            <div className="flex flex-wrap items-center gap-3 rounded-lg border border-border/70 bg-muted/40 p-3">
              <p className="min-w-0 flex-1 basis-56 text-sm">{discordServers.length === 0 ? 'The bot isn’t in a Discord server yet. Add it, then read the channels again.' : 'The bot can’t see any text channel. Let it view one in Discord, then read the channels again.'}</p>
              {bot.invite_url && discordServers.length === 0 && (
                <Button asChild variant="outline" size="sm"><a href={bot.invite_url} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faPlus} />Add to Discord</a></Button>
              )}
            </div>
          )}
        </div>
        <div className="rounded-lg border border-border/70 bg-muted/40 p-4">
          <SwitchRow id="live-message-people" label="Show who is watching" checked={form.showPeople} onChange={(showPeople) => onChange({ showPeople })} disabled={!form.live}
            hint="Adds MUM names to streams. Everyone who can read the channel sees them. IP addresses are never shown." />
        </div>
      </CardContent>
    </Card>
  )
}
