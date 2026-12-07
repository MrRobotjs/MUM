import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronDown, faImage } from '@fortawesome/free-solid-svg-icons'
import { useDiscoverSeason } from '../../hooks/useDiscover'
import type { DiscoverDetails, DiscoverEpisode } from '../../lib/discover'
import { seasonChoices } from '../../lib/requests'
import { formatCalendarDate } from '../../util/calendarDates'
import { cn } from '@/lib/utils'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Skeleton } from '@/components/ui/skeleton'

const Pill = ({ className, children }: { className: string; children: string }) => (
  <span className={cn('inline-flex shrink-0 rounded-full px-2.5 py-0.5 text-xs font-semibold text-white', className)}>{children}</span>
)

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

const Episode = ({ episode }: { episode: DiscoverEpisode }) => {
  const [failed, setFailed] = useState(false)
  return (
    <li className="flex flex-col-reverse gap-3 py-4 sm:flex-row sm:items-start">
      <div className="min-w-0 flex-1 space-y-1.5">
        <div className="flex flex-wrap items-center gap-2">
          <h4 className="font-semibold">{episode.episode_number} - {episode.name || `Episode ${episode.episode_number}`}</h4>
          {episode.air_date ? <span className="rounded-full border px-2 py-0.5 text-xs text-muted-foreground">{formatCalendarDate(episode.air_date, 'full')}</span> : null}
          {episode.runtime ? <span className="text-xs text-muted-foreground">{episode.runtime} min</span> : null}
          {episode.available ? <Pill className="bg-green-500">Available</Pill> : null}
        </div>
        {episode.overview ? <p className="text-sm leading-relaxed text-muted-foreground">{episode.overview}</p> : null}
      </div>
      <div className="aspect-video w-full shrink-0 overflow-hidden rounded-lg bg-muted/30 ring-1 ring-border sm:w-48">
        {episode.still_url && !failed ? <img src={episode.still_url} alt="" loading="lazy" className="h-full w-full object-cover" onError={() => setFailed(true)} />
          : <div className="flex h-full items-center justify-center text-muted-foreground/40"><FontAwesomeIcon icon={faImage} className="text-2xl" /></div>}
      </div>
    </li>
  )
}

/** A season's episodes, loaded when its row is opened. */
const SeasonEpisodes = ({ details, number }: { details: DiscoverDetails; number: number }) => {
  const { season, error, loading } = useDiscoverSeason(details, number)
  if (error) return <p className="py-4 text-sm text-muted-foreground">{(error as Error).message}</p>
  if (loading || !season) return <div className="space-y-3 py-4">{Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="h-20 w-full" />)}</div>
  if (season.episodes.length === 0) return <p className="py-4 text-sm text-muted-foreground">TMDB lists no episodes for this season yet.</p>
  return <ul className="divide-y divide-border/70">{season.episodes.map((e) => <Episode key={e.episode_number} episode={e} />)}</ul>
}

/**
 * A show's seasons, each opening to its episodes: name, air date, overview
 * and still, and whether a media server has it. Episodes need TMDB.
 */
export const SeasonList = ({ details }: { details: DiscoverDetails }) => {
  const [open, setOpen] = useState<number[]>([])
  const choices = seasonChoices(details)
  if (choices.length === 0) return <p className="text-sm text-muted-foreground">TMDB lists no seasons for this show.</p>
  return (
    <ul className="space-y-2">
      {choices.map((c) => {
        const expanded = open.includes(c.season_number)
        return (
          <li key={c.season_number}>
            <Collapsible open={expanded} onOpenChange={(next) => setOpen(next ? [...open, c.season_number] : open.filter((n) => n !== c.season_number))}
              className="overflow-hidden rounded-lg border">
              <CollapsibleTrigger className="flex w-full items-center gap-3 bg-muted/40 px-4 py-3 text-left transition-colors hover:bg-muted/70" disabled={details.source !== 'tmdb'}>
                <span className="min-w-0 flex-1 truncate font-semibold">{c.name}</span>
                {c.episode_count ? <span className="text-sm text-muted-foreground">{plural(c.episode_count, 'episode')}</span> : null}
                {c.state === 'available' ? <Pill className="bg-green-500">Available</Pill> : c.state === 'requested' ? <Pill className="bg-yellow-500">Requested</Pill> : null}
                {details.source === 'tmdb' ? <FontAwesomeIcon icon={faChevronDown} className={cn('size-3.5 text-muted-foreground transition-transform', expanded && 'rotate-180')} /> : null}
              </CollapsibleTrigger>
              <CollapsibleContent className="px-4">
                {expanded ? <SeasonEpisodes details={details} number={c.season_number} /> : null}
              </CollapsibleContent>
            </Collapsible>
          </li>
        )
      })}
    </ul>
  )
}
