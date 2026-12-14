import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faChevronDown } from '@fortawesome/free-solid-svg-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Badge as TintBadge } from '../common/Badge'
import { ServiceIcon } from '../services/ServiceIcon'
import { getServiceMeta, getServicePalette } from '@/config/mediaServiceMetadata'
import { serverColorStyle } from '@/lib/serverColor'
import { cn } from '@/lib/utils'
import type { DestinationServer, TriggerServers } from '../../lib/destinations'

/**
 * A type's servers show as chips that wrap onto more lines; only a very long
 * list turns into a searchable dropdown.
 */
export const SERVER_CHIP_LIMIT = 20

/** Every server, or whole service types plus single servers of any type. */
export type ServerChoice = { allServers: boolean; serviceTypes: string[]; servers: number[] }

export const serviceLabel = (type: string) => getServiceMeta(type).label

const EVERY: ServerChoice = { allServers: true, serviceTypes: [], servers: [] }
// Nothing chosen means every server.
const settle = (serviceTypes: string[], servers: number[]): ServerChoice =>
  serviceTypes.length === 0 && servers.length === 0 ? EVERY : { allServers: false, serviceTypes, servers }

/** Choosing or unchoosing every server of a type; its single servers give way to it. */
export function toggleType(value: ServerChoice, type: string, all: DestinationServer[]): ServerChoice {
  const types = value.allServers ? [] : value.serviceTypes
  const servers = value.allServers ? [] : value.servers
  if (types.includes(type)) return settle(types.filter((t) => t !== type), servers)
  const ofType = new Set(all.filter((s) => s.serviceType === type).map((s) => s.id))
  return settle([...types, type], servers.filter((id) => !ofType.has(id)))
}

/**
 * Choosing or unchoosing one server. Choosing one of a whole type that's
 * chosen narrows that type to the one server.
 */
export function toggleServer(value: ServerChoice, server: DestinationServer): ServerChoice {
  const types = value.allServers ? [] : value.serviceTypes
  const servers = value.allServers ? [] : value.servers
  if (types.includes(server.serviceType)) return settle(types.filter((t) => t !== server.serviceType), [...servers, server.id])
  return settle(types, servers.includes(server.id) ? servers.filter((id) => id !== server.id) : [...servers, server.id])
}

/** How much of a type is chosen, for its chip. */
function typeCount(value: ServerChoice, type: string, all: DestinationServer[]) {
  if (value.allServers) return ''
  if (value.serviceTypes.includes(type)) return 'All'
  const n = all.filter((s) => s.serviceType === type && value.servers.includes(s.id)).length
  return n ? String(n) : ''
}

/**
 * Which servers an destination posts playback and server events from. The type
 * chips show one type's servers at a time; what's chosen in each type is
 * kept while looking at another, so one destination can hear from several types.
 */
export function DestinationServersPicker({ servers, value, onChange, viewing, onView }: {
  servers: DestinationServer[]
  value: ServerChoice
  onChange: (next: ServerChoice) => void
  viewing: string // the open type, or '' for none
  onView: (type: string) => void
}) {
  const types = [...new Set(servers.map((s) => s.serviceType))]
  const scope = servers.filter((s) => s.serviceType === viewing)
  const wholeType = !value.allServers && value.serviceTypes.includes(viewing)
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-2" role="group" aria-label="Server type">
        <Button type="button" size="sm" variant={value.allServers ? 'default' : 'outline'} aria-pressed={value.allServers} onClick={() => onChange(EVERY)}>All servers</Button>
        {types.map((type) => {
          const open = viewing === type
          const count = typeCount(value, type, servers)
          return (
            <Button key={type} type="button" size="sm" variant="outline" aria-expanded={open} aria-label={count ? `${serviceLabel(type)}, ${count === 'All' ? 'all' : count} chosen` : serviceLabel(type)} onClick={() => onView(open ? '' : type)}
              className={cn(open && 'border-primary ring-1 ring-primary')}>
              <ServiceIcon serviceType={type} className="size-4" />{serviceLabel(type)}
              {count ? <span className="rounded-full bg-primary px-1.5 text-xs text-primary-foreground">{count}</span> : null}
            </Button>
          )
        })}
      </div>
      {viewing ? (
        scope.length > SERVER_CHIP_LIMIT
          ? <ServerList servers={scope} type={viewing} all={servers} value={value} onChange={onChange} />
          : (
            <div className="flex flex-wrap gap-2 border-l-2 border-border pl-3" role="group" aria-label="Servers">
              <Button type="button" size="sm" variant={wholeType ? 'default' : 'outline'} aria-pressed={wholeType} onClick={() => onChange(toggleType(value, viewing, servers))}>
                {wholeType ? <FontAwesomeIcon icon={faCheck} className="size-3" /> : null}All {serviceLabel(viewing)} servers
              </Button>
              {scope.map((server) => {
                const pressed = !value.allServers && value.servers.includes(server.id)
                return (
                  <Button key={server.id} type="button" size="sm" variant={pressed ? 'default' : 'outline'} aria-pressed={pressed} onClick={() => onChange(toggleServer(value, server))} className="max-w-full">
                    {pressed ? <FontAwesomeIcon icon={faCheck} className="size-3" /> : null}
                    <span className="truncate">{server.name}</span>
                  </Button>
                )
              })}
            </div>
          )
      ) : null}
    </div>
  )
}

function ServerList({ servers, type, all, value, onChange }: { servers: DestinationServer[]; type: string; all: DestinationServer[]; value: ServerChoice; onChange: (next: ServerChoice) => void }) {
  const [query, setQuery] = useState('')
  const search = query.trim().toLowerCase()
  const shown = servers.filter((s) => !search || s.name.toLowerCase().includes(search))
  const wholeType = !value.allServers && value.serviceTypes.includes(type)
  const names = servers.filter((s) => !value.allServers && value.servers.includes(s.id)).map((s) => s.name)
  const allLabel = `All ${serviceLabel(type)} servers`
  const summary = wholeType ? allLabel : names.length === 0 ? 'Choose servers…' : names.length <= 2 ? names.join(', ') : `${names.length} servers`
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button type="button" variant="outline" aria-label="Servers" className={cn('h-9 w-full justify-between font-normal sm:w-80', !wholeType && names.length === 0 && 'text-muted-foreground')}>
          <span className="truncate">{summary}</span>
          <FontAwesomeIcon icon={faChevronDown} className="size-3 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-(--radix-popover-trigger-width) min-w-72 space-y-2 p-2">
        <Input autoFocus placeholder="Search servers" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="Search servers" />
        <label className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-muted">
          <Checkbox checked={wholeType} onCheckedChange={() => onChange(toggleType(value, type, all))} />
          <span className="font-medium">{allLabel}</span>
        </label>
        <div className="max-h-72 overflow-y-auto">
          {shown.length === 0 ? <p className="px-2 py-2 text-sm text-muted-foreground">No server matches.</p> : null}
          {shown.map((server) => (
            <label key={server.id} className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-muted">
              <Checkbox checked={!value.allServers && value.servers.includes(server.id)} onCheckedChange={() => onChange(toggleServer(value, server))} />
              <span className="truncate">{server.name}</span>
            </label>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  )
}

/** One place a trigger can come from: a whole type, or one server. */
export type ReachSource = { key: string; label: string; serviceType: string; color: string | null }

/** Where a trigger can come from with the current choice; off when nowhere can send it. */
export function triggerReach(kind: TriggerServers, all: DestinationServer[], value: ServerChoice): { text: string; sources: ReachSource[]; off: boolean } {
  if (kind === '') return { text: 'Not tied to a server', sources: [], off: false }
  if (value.allServers) return { text: kind === 'playback' ? 'All servers that report playback' : 'All servers', sources: [], off: false }
  const types = value.serviceTypes.filter((type) => kind !== 'playback' || all.some((s) => s.serviceType === type && s.playback))
  const servers = all.filter((s) => value.servers.includes(s.id) && (kind !== 'playback' || s.playback))
  const sources: ReachSource[] = [
    ...types.map((type) => ({ key: `type-${type}`, label: `All ${serviceLabel(type)} servers`, serviceType: type, color: null })),
    ...servers.map((s) => ({ key: `server-${s.id}`, label: s.name, serviceType: s.serviceType, color: s.color })),
  ]
  if (sources.length === 0) return { text: kind === 'playback' ? 'None of the chosen servers report playback' : 'Choose a server', sources, off: true }
  return { text: sources.map((s) => s.label).join(' · '), sources, off: false }
}

/**
 * Where a trigger can come from within one open type, for its tags: the
 * whole type, its chosen servers, or none yet.
 */
export function typeReach(kind: TriggerServers, all: DestinationServer[], value: ServerChoice, type: string): ReturnType<typeof triggerReach> {
  if (kind === '') return { text: 'Not tied to a server', sources: [], off: false }
  const ofType = all.filter((s) => s.serviceType === type && (kind !== 'playback' || s.playback))
  if (value.allServers || value.serviceTypes.includes(type)) {
    return ofType.length
      ? { text: `All ${serviceLabel(type)} servers`, sources: [{ key: `type-${type}`, label: `All ${serviceLabel(type)} servers`, serviceType: type, color: null }], off: false }
      : { text: `${serviceLabel(type)} doesn’t report playback`, sources: [], off: true }
  }
  const sources = ofType.filter((s) => value.servers.includes(s.id)).map((s) => ({ key: `server-${s.id}`, label: s.name, serviceType: s.serviceType, color: s.color }))
  return sources.length ? { text: sources.map((s) => s.label).join(' · '), sources, off: false } : { text: `No ${serviceLabel(type)} server chosen`, sources, off: true }
}

/** Whether a type's servers can send playback triggers at all. */
export const typeReportsPlayback = (all: DestinationServer[], type: string) => all.some((s) => s.serviceType === type && s.playback)

/** Whether anything chosen can send playback triggers. */
export const choiceReportsPlayback = (all: DestinationServer[], value: ServerChoice) =>
  value.allServers || triggerReach('playback', all, value).sources.length > 0

/** A trigger's tags: each server in its own colour, or one plain tag. */
export function ReachTags({ reach, kind }: { reach: ReturnType<typeof triggerReach>; kind: TriggerServers }) {
  if (reach.sources.length === 0) {
    return (
      <Badge variant={reach.off || kind === '' ? 'secondary' : 'outline'} title={reach.text}
        className={cn('max-w-full truncate font-normal', !reach.off && kind !== '' && 'border-transparent bg-primary/10 text-primary')}>
        {reach.text}
      </Badge>
    )
  }
  return (
    <span className="inline-flex flex-wrap justify-end gap-1" title={reach.text}>
      {reach.sources.map((source) => (
        <span key={source.key} style={serverColorStyle(source.serviceType, source.color)} className="inline-flex">
          <TintBadge color={getServicePalette(source.serviceType).avatar} icon={<ServiceIcon serviceType={source.serviceType} />} maxLabelWidth="160px" hover={false}>{source.label}</TintBadge>
        </span>
      ))}
    </span>
  )
}
