import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFolder } from '@fortawesome/free-solid-svg-icons'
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
import { Badge } from '@/components/ui/badge'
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

  const send = async () => {
    if (!input || !title) return
    setSending(true)
    try {
      const { created } = await createRequest(input)
      success(created ? `${title.title} requested.` : `Someone already asked for ${title.title}; you’ll follow their request.`)
      setSelected([])
      await refresh()
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSending(false)
    }
  }

  return { allowed, canRequest, input, send, sending, selected, setSelected }
}
