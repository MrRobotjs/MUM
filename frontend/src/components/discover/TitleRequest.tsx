import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleInfo, faFolder } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import type { DiscoverAvailability, DiscoverDetails, DiscoverTitle } from '../../lib/discover'
import { REQUEST_STATUS_LABELS, createRequest, describeRequestedSeasons, requestPermission, seasonChoices, type RequestInput } from '../../lib/requests'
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
import { Checkbox } from '@/components/ui/checkbox'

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
              const badge = <TintBadge color={tint} icon={<FontAwesomeIcon icon={faFolder} />} maxLabelWidth="140px">{a.library}</TintBadge>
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

/** Where the title's request stands, without saying who else asked. */
export const RequestState = ({ title }: { title: DiscoverTitle }) => {
  const state = title.request
  if (!state) return null
  const seasons = title.media_type === 'tv' ? describeRequestedSeasons(state.seasons) : null
  return (
    <p className="text-sm">
      <Badge variant="secondary" className="mr-2">{REQUEST_STATUS_LABELS[state.status]}</Badge>
      {state.mine ? 'You requested this' : 'Someone has requested this'}{seasons ? ` · ${seasons}` : ''}.
    </p>
  )
}

/** Seasons to request: complete and already requested seasons can't be picked. */
export const SeasonPicker = ({ details, selected, onChange, disabled }: { details: DiscoverDetails; selected: number[]; onChange: (next: number[]) => void; disabled?: boolean }) => {
  const choices = seasonChoices(details)
  const open = choices.filter((c) => c.state === 'open').map((c) => c.season_number)
  if (choices.length === 0) return <p className="text-sm text-muted-foreground">TMDB lists no seasons for this show.</p>
  const all = open.length > 0 && open.every((n) => selected.includes(n))
  return (
    <div className="space-y-2">
      {open.length > 1 && !disabled ? (
        <label className="flex items-center gap-2 text-sm font-medium">
          <Checkbox checked={all} onCheckedChange={(on) => onChange(on === true ? open : [])} />Every season
        </label>
      ) : null}
      <ul className="divide-y divide-border/70 rounded-lg border border-border/70">
        {choices.map((c) => (
          <li key={c.season_number}>
            <label className="flex items-center gap-3 px-3 py-2 text-sm">
              {disabled ? null : (
                <Checkbox disabled={c.state !== 'open'} checked={c.state !== 'open' || selected.includes(c.season_number)}
                  onCheckedChange={(on) => onChange(on === true ? [...selected, c.season_number].sort((a, b) => a - b) : selected.filter((n) => n !== c.season_number))} />
              )}
              <span className="min-w-0 flex-1 truncate">{c.name}</span>
              {c.episode_count ? <span className="text-xs text-muted-foreground">{c.episode_count} {c.episode_count === 1 ? 'episode' : 'episodes'}</span> : null}
              {c.state === 'available' ? <Badge variant="outline">Available</Badge> : c.state === 'requested' ? <Badge variant="secondary">Requested</Badge> : null}
            </label>
          </li>
        ))}
      </ul>
    </div>
  )
}

const SEASON_STATES = {
  open: { label: 'Not requested', className: 'bg-primary text-primary-foreground' },
  requested: { label: 'Requested', className: 'bg-yellow-500 text-white' },
  available: { label: 'Available', className: 'bg-green-500 text-white' },
} as const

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
  const choices = seasonChoices(details)
  const openSeasons = choices.filter((c) => c.state === 'open').map((c) => c.season_number)
  const all = openSeasons.length > 0 && openSeasons.every((n) => request.selected.includes(n))
  const count = request.selected.length
  const toggle = (n: number, on: boolean) => request.setSelected(on ? [...request.selected, n].sort((a, b) => a - b) : request.selected.filter((s) => s !== n))
  const submit = async () => { if (await request.send()) onOpenChange(false) }
  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} size="md" title="Request show" description={details.title}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={request.sending}>Cancel</Button>
          <Button onClick={() => void submit()} disabled={!request.input || request.sending}>
            {request.sending ? <Spinner className="size-4" /> : null}
            {count === 0 ? 'Select seasons' : `Request ${count} ${count === 1 ? 'season' : 'seasons'}`}
          </Button>
        </>
      }>
      <div className="space-y-4">
        <Alert>
          <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
          <AlertDescription>An administrator reviews requests before they’re sent.</AlertDescription>
        </Alert>
        <div className="overflow-hidden rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow className="bg-muted/40 hover:bg-muted/40">
                <TableHead className="w-14">
                  <Switch checked={all} onCheckedChange={(on) => request.setSelected(on ? openSeasons : [])} disabled={openSeasons.length === 0} aria-label="Every season" />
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
                    <Switch checked={c.state !== 'open' || request.selected.includes(c.season_number)} disabled={c.state !== 'open'}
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
      </div>
    </ResponsiveDialog>
  )
}

/**
 * What this account can request for a title, and sending it. A movie on a
 * media server, or one already requested, has nothing left to ask for; a show
 * can still miss seasons.
 */
export function useTitleRequest(title: DiscoverTitle | undefined, details: DiscoverDetails | undefined) {
  const { hasPermission } = useAuth()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [selected, setSelected] = useState<number[]>([])
  const [sending, setSending] = useState(false)

  const allowed = Boolean(title) && hasPermission(requestPermission(title!.media_type))
  const openSeasons = details?.media_type === 'tv' ? seasonChoices(details).filter((c) => c.state === 'open').map((c) => c.season_number) : []
  const canRequest = Boolean(title) && allowed && (title!.media_type === 'movie' ? title!.availability.length === 0 && !title!.request : openSeasons.length > 0)
  const tvdb = title?.tvdb_id ? { tvdb_id: title.tvdb_id } : {}
  const input: RequestInput | null = !canRequest || !title ? null : title.media_type === 'movie' ? { media_type: 'movie', tmdb_id: title.tmdb_id }
    : selected.length === 0 ? null : selected.length === openSeasons.length ? { media_type: 'tv', tmdb_id: title.tmdb_id, ...tvdb, all_seasons: true }
    : { media_type: 'tv', tmdb_id: title.tmdb_id, ...tvdb, seasons: selected }

  /** Sends the request; true once it's made, so a dialog can close. */
  const send = async () => {
    if (!input || !title) return false
    setSending(true)
    try {
      const { created } = await createRequest(input)
      success(created ? `${title.title} requested.` : `Someone already asked for ${title.title}; you’ll follow their request.`)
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

  return { allowed, canRequest, input, send, sending, selected, setSelected }
}
