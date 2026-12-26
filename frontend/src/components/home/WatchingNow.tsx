import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faPause, faPlay } from '@fortawesome/free-solid-svg-icons'
import { getServiceMeta } from '@/config/mediaServiceMetadata'
import { serverColorStyle } from '@/lib/serverColor'
import { cn } from '@/lib/utils'
import type { ActiveSession } from '@/types/streaming'
import { Poster } from '../library/LibraryOverview'
import { ServiceIcon } from '../services/ServiceIcon'
import { HomeSection } from './HomeSection'

const kindLabel = (kind: string) => (kind.toLowerCase() === 'musicvideo' ? 'Music Video' : kind)

/** The Streaming page's card, with only what its own viewer needs. */
const StreamCard = ({ stream, color }: { stream: ActiveSession; color?: string }) => {
  const playing = stream.state === 'playing', known = stream.position_seconds !== undefined, timed = known && Boolean(stream.duration_seconds)
  const percent = Math.min(100, Math.round(stream.progress))
  const under = [stream.grandparent_title, stream.parent_title].filter(Boolean).join(' - ')
  const details = [['Quality', stream.quality_detail], ['Device', stream.player_title]].filter(([, value]) => value)
  return (
    <li style={serverColorStyle(stream.service_type, color)} className="relative flex flex-col overflow-hidden rounded-xl border border-border/50 bg-surface shadow-lg sm:rounded-2xl">
      <div className={cn('pointer-events-none absolute inset-0', getServiceMeta(stream.service_type).streamingGradient)} />
      <div className="relative z-10 flex h-full flex-col text-surface-foreground">
        <div className="flex gap-4 p-4 pb-3">
          <Poster key={stream.thumb_url} url={stream.thumb_url ?? null} title={stream.media_title} className="h-24 w-16 shrink-0 rounded-md shadow-md sm:h-32 sm:w-24" />
          <div className="flex min-w-0 flex-1 flex-col justify-center gap-0.5">
            <h3 className="line-clamp-2 text-lg leading-tight font-bold wrap-anywhere sm:text-xl">{stream.media_title || 'Unknown Title'}</h3>
            <div className="flex flex-col text-sm text-muted-foreground sm:text-base">
              {under ? <span className="truncate opacity-90" title={under}>{under}</span> : null}
              <span className="text-xs text-muted-foreground/80 capitalize sm:text-sm">{[stream.year, kindLabel(stream.media_type)].filter(Boolean).join(' • ')}</span>
              <span className="mt-1 inline-flex min-w-0 items-center gap-1 text-[10px] tracking-widest text-muted-foreground/70 uppercase"><ServiceIcon serviceType={stream.service_type} className="size-3 shrink-0 text-[10px]" /><span className="truncate">{stream.server_name}</span></span>
            </div>
          </div>
        </div>
        <div className="flex items-center justify-between px-4 py-1.5 text-[10px] font-bold tracking-wider text-muted-foreground uppercase">
          <div className="flex items-center gap-2">
            <span className={playing ? 'text-green-500' : 'text-amber-500'}><FontAwesomeIcon icon={playing ? faPlay : faPause} className="mr-1" />{playing ? 'Playing' : 'Paused'}</span>
            {known ? <><span className="text-muted-foreground/50">|</span><span>{stream.current_time}{timed ? ` / ${stream.duration}` : ''}</span></> : null}
          </div>
          {timed ? <span>{percent}%</span> : null}
        </div>
        <div className="relative h-1 w-full bg-muted" role="progressbar" aria-label={`${stream.media_title} progress`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={timed ? percent : undefined}>
          <div className={cn('absolute top-0 left-0 h-full', playing ? 'bg-green-500' : 'bg-amber-500')} style={{ width: `${timed ? percent : 0}%` }} />
        </div>
        {details.length ? (
          <dl className="flex flex-1 flex-col gap-2 p-4 text-xs sm:text-sm">
            {details.map(([label, value]) => <div key={label} className="flex items-start gap-3"><dt className="min-w-12 font-medium text-muted-foreground">{label}</dt><dd className="min-w-0 font-medium wrap-anywhere text-foreground/90">{value}</dd></div>)}
          </dl>
        ) : null}
      </div>
    </li>
  )
}

/** What the signed-in person is playing right now, on every server they have. */
export const WatchingNow = ({ streams, colors }: { streams: ActiveSession[]; colors: Record<string, string> }) => streams.length ? (
  <HomeSection title="Watching now">
    <ul className="grid gap-4 lg:grid-cols-2">{streams.map((stream) => <StreamCard key={stream.session_key} stream={stream} color={colors[stream.session_key]} />)}</ul>
  </HomeSection>
) : null
