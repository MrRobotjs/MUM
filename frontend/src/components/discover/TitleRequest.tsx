import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFolder } from '@fortawesome/free-solid-svg-icons'
import { useAuth } from '../../contexts/AuthContext'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { useRequestAllowance } from '../../hooks/useRequestAllowance'
import { allowanceFor } from '../../lib/requestLimits'
import { REQUEST_STAGE_ABOUT, requestStage } from '../../lib/requestStage'
import { requestedStatus, type DiscoverAvailability, type DiscoverDetails, type DiscoverTitle } from '../../lib/discover'
import { describeRequestedSeasons, openSeasons, requestPermission, seasonChoices, type RequestInput, type RequestableTitle } from '../../lib/requests'
import { useServerRoutes } from '../../lib/serverRoutes'
import { serverColorStyle } from '../../lib/serverColor'
import { appLinks } from '../../router/appLinks'
import { getServicePalette } from '../../config/mediaServiceMetadata'
import { Badge as TintBadge } from '../common/Badge'
import { ServiceIcon } from '../services/ServiceIcon'
import { cn } from '@/lib/utils'
import { SeasonStatusBadge, StatusPill } from './StatusBadges'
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

/** Where the title's request stands and what that means, without saying who else asked; the 4K request has its own line. */
export const RequestState = ({ title, fourK = false }: { title: RequestableTitle; fourK?: boolean }) => {
  const state = fourK ? title.request_4k : title.request
  if (!state) return null
  const seasons = title.media_type === 'tv' ? describeRequestedSeasons(state.seasons) : null
  return (
    <p className="text-sm">
      <span className="mr-2 inline-flex align-middle"><StatusPill {...requestedStatus(state, fourK ? '4K ' : '')} size="sm" /></span>
      {`${REQUEST_STAGE_ABOUT[requestStage(state)]} `}
      {state.mine ? 'You requested this' : state.following ? 'You’re following this request' : 'Someone has requested this'}{fourK ? ' in 4K' : ''}{seasons ? ` · ${seasons}` : ''}.
    </p>
  )
}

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
            <TableHead className="text-xs whitespace-normal md:whitespace-nowrap uppercase tracking-wide"># of episodes</TableHead>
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
                <SeasonStatusBadge state={c.state} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

/**
 * What this account can request for a title; the request window sends it. A movie or album on a
 * media server, or one already requested, has nothing left to ask for; a show
 * can still miss seasons. With fourK the request is for the 4K app: only a
 * 4K copy or an open 4K request leaves nothing to ask for. forOthers is true
 * for people who may request for someone else; they too can only ask for what
 * nobody has asked for yet. offered says whether Request opens anything.
 */
export function useTitleRequest(title: RequestableTitle | undefined, details: DiscoverDetails | undefined, fourK = false) {
  const { hasPermission } = useAuth()
  const { allows } = useDiscoverFeature()
  const [selected, setSelected] = useState<number[]>([])

  const allowed = Boolean(title) && allows(title!.media_type, fourK) && hasPermission(requestPermission(title!.media_type)) &&
    (!fourK || hasPermission(requestPermission(title!.media_type, true)))
  const open = details?.media_type === 'tv' ? openSeasons(details, fourK) : []
  const isShow = title?.media_type === 'tv'
  const wholeOpen = fourK ? !title?.available_4k && !title?.request_4k : title?.availability.length === 0 && !title?.request
  // Something nobody has asked for yet. Nobody can request a blocked title.
  const unrequested = Boolean(title) && !title!.blocked && (isShow ? open.length > 0 : Boolean(wholeOpen))
  const canRequest = allowed && unrequested
  const forOthers = Boolean(title) && !title!.blocked && allows(title!.media_type, fourK) && hasPermission('request_for_others')
  const offered = canRequest || (forOthers && unrequested)
  // Request limits: what's left of this type, null when no limit applies.
  const limit = allowanceFor(useRequestAllowance(canRequest), !title || isShow ? 'season' : title.media_type === 'album' ? 'album' : 'movie')
  const overLimit = limit !== null && (isShow ? selected.length > limit.left : limit.left === 0)
  const tvdb = title?.media_type === 'tv' && title.tvdb_id ? { tvdb_id: title.tvdb_id } : {}
  const quality = fourK ? { is_4k: true as const } : {}
  const input: RequestInput | null = !canRequest || !title || overLimit ? null : title.media_type === 'album' ? { media_type: 'album', album_id: title.album_id }
    : title.media_type === 'movie' ? { media_type: 'movie', tmdb_id: title.tmdb_id, ...quality }
    : selected.length === 0 ? null : selected.length === open.length ? { media_type: 'tv', tmdb_id: title.tmdb_id, ...tvdb, all_seasons: true, ...quality }
    : { media_type: 'tv', tmdb_id: title.tmdb_id, ...tvdb, seasons: selected, ...quality }

  return { allowed, canRequest, forOthers, offered, input, selected, setSelected, fourK, limit }
}
