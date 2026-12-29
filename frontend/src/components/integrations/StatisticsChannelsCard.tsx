import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChartSimple, faChevronDown, faLock, faPlus } from '@fortawesome/free-solid-svg-icons'
import { useDiscordBotChannels } from '../../hooks/useDiscordBot'
import { likelyDiscordServer, statisticsCategories, statisticsChannelsProblem, type DiscordBot, type DiscordBotForm, type StatisticsLayout } from '../../lib/discordBot'
import { DiscordServerSelect } from './DiscordServerSelect'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { IconCircle } from '@/components/ui/icon-circle'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Switch } from '@/components/ui/switch'

const LAYOUTS: { value: StatisticsLayout; label: string; about: string }[] = [
  { value: 'one_category', label: 'One category for everything', about: 'Streams from all chosen servers are added together.' },
  { value: 'per_server', label: 'One category for each server', about: 'Each chosen server gets its own numbers.' },
]

type StatisticsChannelsCardProps = { bot: DiscordBot; form: DiscordBotForm; onChange: (change: Partial<DiscordBotForm>) => void }

/** The locked channels with a number in their name: whether they are on, where, and how they are grouped. */
export const StatisticsChannelsCard = ({ bot, form, onChange }: StatisticsChannelsCardProps) => {
  const { discordServers } = useDiscordBotChannels(bot.token_set)
  const { on, layout, discordServerId } = form.channels
  const change = (next: Partial<DiscordBotForm['channels']>) => onChange({ channels: { ...form.channels, ...next } })
  const categories = statisticsCategories(form, bot.servers)
  const count = categories.reduce((sum, category) => sum + category.channels.length, 0)
  const left = categories.reduce((sum, category) => sum + category.left, 0)
  const problem = on && bot.statistics_channels.enabled ? bot.statistics_channels.problem : null

  // The likely server is chosen along with turning it on: the live message's, or the only one there is.
  const turn = (next: boolean) => change({ on: next, discordServerId: discordServerId || (next ? likelyDiscordServer(bot, discordServers) : '') })

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <IconCircle icon={faChartSimple} className="size-10" />
            <div>
              <CardTitle className="mb-1"><Label htmlFor="statistics-channels" className="text-xl font-semibold">Statistics Channels</Label></CardTitle>
              <CardDescription>Locked channels in Discord’s sidebar with a number in their name.</CardDescription>
            </div>
          </div>
          <Switch id="statistics-channels" checked={on} onCheckedChange={turn} />
        </div>
      </CardHeader>
      <CardContent className="space-y-5">
        {problem && (
          <div className="flex flex-wrap items-center gap-3">
            <p role="status" className="min-w-0 flex-1 basis-56 text-sm text-status-warning">{statisticsChannelsProblem(problem)}</p>
            {problem === 'no_access' && bot.invite_url && (
              <Button asChild variant="outline" size="sm"><a href={bot.invite_url} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faPlus} />Give access</a></Button>
            )}
          </div>
        )}
        <DiscordServerSelect id="statistics-channels-server" value={discordServerId} servers={discordServers} saved={bot.statistics_channels.discord_server} on={on}
          about="Everyone in this Discord server can see the channels, unless you hide the category in Discord." onChange={(id) => change({ discordServerId: id })} />
        <RadioGroup aria-label="Layout" value={layout} disabled={!on} onValueChange={(next) => change({ layout: next as StatisticsLayout })}>
          {LAYOUTS.map((choice) => (
            <div key={choice.value} className="flex items-start gap-3">
              <RadioGroupItem id={`statistics-channels-${choice.value}`} value={choice.value} aria-describedby={`statistics-channels-${choice.value}-about`} className="mt-0.5" />
              <div className="space-y-1">
                <Label htmlFor={`statistics-channels-${choice.value}`} className="cursor-pointer">{choice.label}</Label>
                <p id={`statistics-channels-${choice.value}-about`} className="text-xs text-muted-foreground">{choice.about}</p>
              </div>
            </div>
          ))}
        </RadioGroup>
        {on && (
          <div className="space-y-1 rounded-lg border border-border/70 bg-muted/40 p-4">
            <p className="text-sm font-medium">{count === 0 ? 'Creates no channels yet' : `Creates ${count} ${count === 1 ? 'channel' : 'channels'} in ${categories.length} ${categories.length === 1 ? 'category' : 'categories'}`}</p>
            <p className="text-xs text-muted-foreground">{count === 0 ? 'Choose at least one server and one statistic below.' : 'Discord limits renaming, so a number changes at most every 10 minutes. The numbers here are examples.'}</p>
            {left > 0 && <p className="text-xs text-status-warning">Discord allows 50 channels in a category, so {left} {left === 1 ? 'library is' : 'libraries are'} left out.</p>}
            {count > 0 && (
              <div className="max-h-80 space-y-3 overflow-y-auto pt-2 text-sm">
                {categories.map((category) => (
                  <div key={category.key}>
                    <p className="flex items-center gap-2 py-1 text-xs font-medium text-muted-foreground"><FontAwesomeIcon icon={faChevronDown} className="size-2.5" /><span className="min-w-0 wrap-anywhere">{category.name}</span></p>
                    <ul>
                      {category.channels.map((channel) => (
                        <li key={channel.key} className="flex items-center gap-2 py-1 pl-4"><FontAwesomeIcon icon={faLock} className="size-3 shrink-0 text-muted-foreground" /><span className="min-w-0 wrap-anywhere">{channel.name}</span></li>
                      ))}
                    </ul>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
