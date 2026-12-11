import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleInfo, faFolder } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { useRefreshRequests } from '../../hooks/useRequests'
import { useRequestAllowance } from '../../hooks/useRequestAllowance'
import { allowanceFor } from '../../lib/requestLimits'
import type { DiscoverAvailability, DiscoverDetails, DiscoverTitle } from '../../lib/discover'
import { REQUEST_STATUS_LABELS, behalfSeasons, createRequest, describeRequestedSeasons, requestPermission, seasonChoices, type RequestInput } from '../../lib/requests'
import { useServerRoutes } from '../../lib/serverRoutes'
import { serverColorStyle } from '../../lib/serverColor'
import { appLinks } from '../../router/appLinks'
import { getServicePalette } from '../../config/mediaServiceMetadata'
import { Badge as TintBadge } from '../common/Badge'
import { ServiceIcon } from '../services/ServiceIcon'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

/** Where a title already is: each server's badge with its libraries' badges,
 * in the server's colour. Administrators can open the item's media page. */
export const AvailabilityList = ({ availability }: { availability: DiscoverAvailability[] }) => {
  const { isAdministrator } = useAuth()
  if (availability.length === 0) return <p className="text-sm text-muted-foreground">Not on any media server yet.</p>
  return isAdministrator ? <LinkedAvailability availability={availability} /> : <AvailabilityBadges availability={availability} />
}

const LinkedAvailability = ({ availability }: { availability: DiscoverAvailability[] }) => {
  const routes = useServerRoutes()
  return <AvailabilityBadges availability={availability} slugFor={(serverId) => routes.slugFor(serverId)} />
}

const AvailabilityBadges = ({ availability, slugFor }: { availability: DiscoverAvailability[]; slugFor?: (serverId: number) => string | undefined }) => {
  const servers = new Map<string, DiscoverAvailability[]>()
  for (const a of availability) servers.set(`${a.service_type}|${a.server}`, [...(servers.get(`${a.service_type}|${a.server}`) ?? []), a])
  return (
    <ul className="space-y-2">
      {[...servers].map(([key, entries]) => {
        const { server, service_type: service, color } = entries[0]
        const tint = getServicePalette(service).avatar
        return (
          <li key={key} style={serverColorStyle(service, color)} className="flex flex-wrap items-center gap-1.5">
            <TintBadge color={tint} icon={<ServiceIcon serviceType={service} />} maxLabelWidth="140px" hover={false}>{server}</TintBadge>
            {entries.map((a) => {
              const slug = a.link ? slugFor?.(a.link.server_id) : undefined
              const badge = <TintBadge color={tint} icon={<FontAwesomeIcon icon={faFolder} />} maxLabelWidth="140px">{a.is_4k ? `${a.library} · 4K` : a.library}</TintBadge>
              return a.link && slug
                ? <Link key={a.library} {...appLinks.media(slug, a.link.library_id, a.link.media_id)} className="inline-flex" title={`Open in ${a.library}`}>{badge}</Link>
                : <span key={a.library} className="inline-flex">{badge}</span>
            })}
          </li>
        )
      })}
    </ul>
  )
}

/** Where the title's request stands, without saying who else asked; the 4K request has its own line. */
export const RequestState = ({ title, fourK = false }: { title: DiscoverTitle; fourK?: boolean }) => {
  const state = fourK ? title.request_4k : title.request
  if (!state) return null
  const seasons = title.media_type === 'tv' ? describeRequestedSeasons(state.seasons) : null
  return (
    <p className="text-sm">
      <Badge variant="secondary" className="mr-2">{fourK ? `4K · ${REQUEST_STATUS_LABELS[state.status]}` : REQUEST_STATUS_LABELS[state.status]}</Badge>
      {state.mine ? 'You requested this' : 'Someone has requested this'}{fourK ? ' in 4K' : ''}{seasons ? ` · ${seasons}` : ''}.
    </p>
  )
}

const SEASON_STATES = {
  open: { label: 'Not requested', className: 'bg-primary text-primary-foreground' },
  requested: { label: 'Requested', className: 'bg-yellow-500 text-white' },
  available: { label: 'Available', className: 'bg-green-500 text-white' },
} as const

/**
 * A show's seasons with their episodes and state. Seasons for which pickable
 * is true have a switch; the header switch picks every pickable one. Others
 * show on as already covered.
 */
export const SeasonTable = ({ choices, selected, setSelected, pickable }: {
  choices: ReturnType<typeof seasonChoices>
  selected: number[]
  setSelected: (seasons: number[]) => void
  pickable: (choice: ReturnType<typeof seasonChoices>[number]) => boolean
}) => {
  const open = choices.filter(pickable).map((c) => c.season_number)
  const all = open.length > 0 && open.every((n) => selected.includes(n))
  const toggle = (n: number, on: boolean) => setSelected(on ? [...selected, n].sort((a, b) => a - b) : selected.filter((s) => s !== n))
  return (
    <div className="overflow-hidden rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow className="bg-muted/40 hover:bg-muted/40">
            <TableHead className="w-14">
              <Switch checked={all} onCheckedChange={(on) => setSelected(on ? open : [])} disabled={open.length === 0} aria-label="Every season" />
            </TableHead>
            <TableHead className="text-xs uppercase tracking-wide">Season</TableHead>
            <TableHead className="text-xs uppercase tracking-wide"># of episodes</TableHead>
            <TableHead className="text-xs uppercase tracking-wide">Status</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {choices.map((c) => (
            <TableRow key={c.season_number}>
              <TableCell>
                <Switch checked={pickable(c) ? selected.includes(c.season_number) : true} disabled={!pickable(c)}
                  onCheckedChange={(on) => toggle(c.season_number, on)} aria-label={c.name} />
              </TableCell>
              <TableCell className="font-medium">{c.name}</TableCell>
              <TableCell>{c.episode_count || '—'}</TableCell>
              <TableCell>
                <span className={cn('inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold', SEASON_STATES[c.state].className)}>{SEASON_STATES[c.state].label}</span>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

/**
 * Requesting a show: every season with its episodes and whether it's open,
 * already requested or on a media server. Open seasons are switched on to
 * request them; the switch in the header picks every open season.
 */
export const RequestSeasonsDialog = ({ details, request, open, onOpenChange }: {
  details: DiscoverDetails
  request: ReturnType<typeof useTitleRequest>
  open: boolean
  onOpenChange: (open: boolean) => void
}) => {
  const count = request.selected.length
  const submit = async () => { if (await request.send()) onOpenChange(false) }
  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} size="md" title={request.fourK ? 'Request show in 4K' : 'Request show'} description={details.title}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={request.sending}>Cancel</Button>
          <Button onClick={() => void submit()} disabled={!request.input || request.sending}>
            {request.sending ? <Spinner className="size-4" /> : null}
            {count === 0 ? 'Select seasons' : request.limit && count > request.limit.left ? `Only ${request.limit.left} left` : `Request ${count} ${count === 1 ? 'season' : 'seasons'}`}
          </Button>
        </>
      }>
      <div className="space-y-4">
        <Alert>
          <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
          <AlertDescription>An administrator reviews requests before they’re sent.</AlertDescription>
        </Alert>
        {request.limit ? <p className={cn('text-sm', count > request.limit.left ? 'text-destructive' : 'text-muted-foreground')}>{request.limit.text}</p> : null}
        <SeasonTable choices={seasonChoices(details, request.fourK)} selected={request.selected} setSelected={request.setSelected} pickable={(c) => c.state === 'open'} />
      </div>
    </ResponsiveDialog>
  )
}

/**
 * What this account can request for a title, and sending it. A movie on a
 * media server, or one already requested, has nothing left to ask for; a show
 * can still miss seasons. With fourK the request is for the 4K server: only a
 * 4K copy or an open 4K request leaves nothing to ask for. forOthers is true
 * for people who may request for someone else; offered says whether Request
 * opens anything, for them or for you.
 */
export function useTitleRequest(title: DiscoverTitle | undefined, details: DiscoverDetails | undefined, fourK = false) {
  const { hasPermission } = useAuth()
  const { allows } = useDiscoverFeature()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [selected, setSelected] = useState<number[]>([])
  const [sending, setSending] = useState(false)

  const allowed = Boolean(title) && allows(title!.media_type, fourK) && hasPermission(requestPermission(title!.media_type)) &&
    (!fourK || hasPermission(requestPermission(title!.media_type, true)))
  const openSeasons = details?.media_type === 'tv' ? seasonChoices(details, fourK).filter((c) => c.state === 'open').map((c) => c.season_number) : []
  const movieOpen = fourK ? !title?.available_4k && !title?.request_4k : title?.availability.length === 0 && !title?.request
  // Nobody can request a blocked title.
  const canRequest = Boolean(title) && allowed && !title!.blocked && (title!.media_type === 'movie' ? Boolean(movieOpen) : openSeasons.length > 0)
  // Someone else can still ask for what's missing, or follow an open request.
  const forOthers = Boolean(title) && !title!.blocked && allows(title!.media_type, fourK) && hasPermission('request_for_others')
  const missing = title?.media_type === 'movie' ? (fourK ? !title.available_4k : title.availability.length === 0)
    : details?.media_type === 'tv' && behalfSeasons(details, fourK).length > 0
  const offered = canRequest || (forOthers && Boolean(missing))
  // Request limits: what's left of this type, null when no limit applies.
  const limit = allowanceFor(useRequestAllowance(canRequest), title?.media_type === 'movie' ? 'movie' : 'season')
  const overLimit = limit !== null && (title?.media_type === 'movie' ? limit.left === 0 : selected.length > limit.left)
  const tvdb = title?.tvdb_id ? { tvdb_id: title.tvdb_id } : {}
  const quality = fourK ? { is_4k: true as const } : {}
  const input: RequestInput | null = !canRequest || !title || overLimit ? null : title.media_type === 'movie' ? { media_type: 'movie', tmdb_id: title.tmdb_id, ...quality }
    : selected.length === 0 ? null : selected.length === openSeasons.length ? { media_type: 'tv', tmdb_id: title.tmdb_id, ...tvdb, all_seasons: true, ...quality }
    : { media_type: 'tv', tmdb_id: title.tmdb_id, ...tvdb, seasons: selected, ...quality }

  /** Sends the request; true once it's made, so a dialog can close. */
  const send = async () => {
    if (!input || !title) return false
    setSending(true)
    try {
      const { created } = await createRequest(input)
      const name = fourK ? `${title.title} in 4K` : title.title
      success(created ? `${name} requested.` : `Someone already asked for ${name}; you’ll follow their request.`)
      setSelected([])
      await refresh()
      return true
    } catch (e) {
      showError((e as Error).message)
      return false
    } finally {
      setSending(false)
    }
  }

  return { allowed, canRequest, forOthers, offered, input, send, sending, selected, setSelected, fourK, limit }
}
