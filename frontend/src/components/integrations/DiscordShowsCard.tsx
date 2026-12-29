import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChartSimple, faChevronRight, faCircleCheck, faDownload, faGaugeHigh, faLayerGroup, faListCheck, faPlay, faRotate, type IconDefinition } from '@fortawesome/free-solid-svg-icons'
import { getServiceMeta } from '@/config/mediaServiceMetadata'
import { LIVE_MESSAGE_STATISTICS, isChannelStatistic, withChoice, type DiscordBotForm, type DiscordBotServer, type LiveMessageStatistic } from '../../lib/discordBot'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { IconCircle } from '@/components/ui/icon-circle'
import { ServiceSettingIcon } from '@/components/users/AccountSettings'
import { cn } from '@/lib/utils'

const ICONS: Record<LiveMessageStatistic, IconDefinition> = {
  status: faCircleCheck, streams: faPlay, transcoding: faRotate, bandwidth: faGaugeHigh, library_totals: faLayerGroup, downloads: faDownload, statistics: faChartSimple,
}

type ShowsProps = { form: DiscordBotForm; onChange: (change: Partial<DiscordBotForm>) => void }

const Heading = ({ children }: { children: string }) => (
  <div className="flex items-end gap-2 border-b pb-2 text-sm">
    <h3 className="min-w-0 flex-1 font-medium">{children}</h3>
    <span className="w-14 text-center text-xs text-muted-foreground sm:w-24">Live message</span>
    <span className="w-14 text-center text-xs text-muted-foreground sm:w-24">Statistics channels</span>
  </div>
)

const Choice = ({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled: boolean; onChange: (on: boolean) => void }) => (
  <span className="flex w-14 shrink-0 justify-center sm:w-24">
    <Checkbox aria-label={label} checked={checked} disabled={disabled} onCheckedChange={(on) => onChange(on === true)} />
  </span>
)

const ServerRow = ({ server, form, onChange }: ShowsProps & { server: DiscordBotServer }) => {
  const [open, setOpen] = useState(false)
  const { channels } = form
  const inMessage = form.servers.includes(server.id)
  const inChannels = channels.servers.includes(server.id)
  const messageLibraries = form.live && inMessage && form.shows.library_totals
  const channelLibraries = channels.on && inChannels && channels.shows.library_totals
  const hint = messageLibraries || channelLibraries ? null : !inMessage && !inChannels ? 'Choose this server to pick its libraries.' : 'Turn on Library totals below to show these.'
  const change = (next: Partial<DiscordBotForm['channels']>) => onChange({ channels: { ...channels, ...next } })
  return (
    <Collapsible open={open} onOpenChange={setOpen} className="border-b last:border-b-0">
      <div className="flex items-center gap-2">
        <CollapsibleTrigger className="flex min-h-11 min-w-0 flex-1 items-center gap-3 py-2 text-left text-sm">
          <FontAwesomeIcon icon={faChevronRight} className={cn('size-3 shrink-0 text-muted-foreground transition-transform', open && 'rotate-90')} />
          <ServiceSettingIcon serviceType={server.service_type} />
          <span className="min-w-0 wrap-anywhere">{server.server_nickname} <span className="text-muted-foreground">{getServiceMeta(server.service_type).label}</span></span>
        </CollapsibleTrigger>
        <Choice label={`Show ${server.server_nickname} in the live message`} checked={inMessage} disabled={!form.live}
          onChange={(on) => { onChange({ servers: withChoice(form.servers, server.id, on) }); if (on) setOpen(true) }} />
        <Choice label={`Show ${server.server_nickname} in statistics channels`} checked={inChannels} disabled={!channels.on}
          onChange={(on) => { change({ servers: withChoice(channels.servers, server.id, on) }); if (on) setOpen(true) }} />
      </div>
      <CollapsibleContent className="pb-2 pl-6 sm:pl-18.5">
        {server.libraries.length === 0 ? <p className="py-1 text-xs text-muted-foreground">MUM knows no libraries on this server yet.</p> : <>
          {hint && <p className="py-1 text-xs text-muted-foreground">{hint}</p>}
          {server.libraries.map((library) => (
            <div key={library.id} className="flex min-h-9 items-center gap-2 text-sm">
              <span className={cn('min-w-0 flex-1 wrap-anywhere', hint && 'text-muted-foreground')}>{library.name}</span>
              <Choice label={`Show ${library.name} in the live message`} checked={form.libraries.includes(library.id)} disabled={!messageLibraries}
                onChange={(on) => onChange({ libraries: withChoice(form.libraries, library.id, on) })} />
              <Choice label={`Show ${library.name} in statistics channels`} checked={channels.libraries.includes(library.id)} disabled={!channelLibraries}
                onChange={(on) => change({ libraries: withChoice(channels.libraries, library.id, on) })} />
            </div>
          ))}
        </>}
      </CollapsibleContent>
    </Collapsible>
  )
}

/** Which servers, libraries and statistics Discord sees. */
export const DiscordShowsCard = ({ servers, form, onChange }: ShowsProps & { servers: DiscordBotServer[] }) => (
  <Card>
    <CardHeader>
      <div className="flex items-center gap-3">
        <IconCircle icon={faListCheck} className="size-10" />
        <div>
          <CardTitle className="mb-1 text-xl font-semibold">What Discord Shows</CardTitle>
          <CardDescription>Nothing is chosen until you choose it, also for servers you add later.</CardDescription>
        </div>
      </div>
    </CardHeader>
    <CardContent className="space-y-6">
      <div>
        <Heading>Media servers</Heading>
        {servers.length === 0
          ? <p className="py-3 text-sm text-muted-foreground">You have no media servers yet.</p>
          : servers.map((server) => <ServerRow key={server.id} server={server} form={form} onChange={onChange} />)}
      </div>
      <div>
        <Heading>Statistics</Heading>
        {LIVE_MESSAGE_STATISTICS.map(({ key, label }) => (
          <div key={key} className="flex min-h-11 items-center gap-2 border-b text-sm last:border-b-0">
            <span className="flex min-w-0 flex-1 items-center gap-3"><FontAwesomeIcon icon={ICONS[key]} className="size-4 shrink-0 text-muted-foreground" />{label}</span>
            <Choice label={`${label} in the live message`} checked={form.shows[key]} disabled={!form.live} onChange={(on) => onChange({ shows: { ...form.shows, [key]: on } })} />
            {isChannelStatistic(key)
              ? <Choice label={`${label} in statistics channels`} checked={form.channels.shows[key]} disabled={!form.channels.on} onChange={(on) => onChange({ channels: { ...form.channels, shows: { ...form.channels.shows, [key]: on } } })} />
              : <span className="w-14 shrink-0 text-center text-xs text-muted-foreground sm:w-24">Not here</span>}
          </div>
        ))}
      </div>
    </CardContent>
  </Card>
)
