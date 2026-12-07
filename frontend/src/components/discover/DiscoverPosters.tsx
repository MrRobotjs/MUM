import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDown, faCheck, faClock, faFilm, faMinus } from '@fortawesome/free-solid-svg-icons'
import { MEDIA_TYPE_LABELS, availabilityLabel, posterStatus, type DiscoverMediaType, type DiscoverTitle } from '../../lib/discover'
import { requestBadge } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { cn } from '@/lib/utils'

const TYPE_COLORS: Record<DiscoverMediaType, string> = { movie: 'bg-blue-500/90', tv: 'bg-purple-600/90' }

/** "Movie" in blue or "Show" in purple, on posters and the title page. */
export const MediaTypeBadge = ({ kind, className }: { kind: DiscoverMediaType; className?: string }) => (
  <span className={cn('rounded-full px-2.5 py-0.5 text-xs font-semibold uppercase tracking-wide text-white shadow-sm', TYPE_COLORS[kind], className)}>
    {MEDIA_TYPE_LABELS[kind]}
  </span>
)

const STATUS_ICONS = {
  available: { icon: faCheck, className: 'bg-green-500 ring-green-300' },
  partial: { icon: faMinus, className: 'bg-green-500 ring-green-300' },
  pending: { icon: faClock, className: 'bg-yellow-500 ring-yellow-300' },
  approved: { icon: faArrowDown, className: 'bg-indigo-500 ring-indigo-300' },
} as const

export type TitleStatus = keyof typeof STATUS_ICONS

/** A round status mark: a tick when a media server has it, a minus for some
 * seasons, a yellow clock while a request waits and an arrow once approved. */
export const StatusIcon = ({ status, label, className }: { status: TitleStatus; label: string; className?: string }) => {
  const { icon, className: colors } = STATUS_ICONS[status]
  return (
    <span role="img" aria-label={label} title={label} className={cn('flex size-6 items-center justify-center rounded-full text-white shadow-sm ring-1', colors, className)}>
      <FontAwesomeIcon icon={icon} className="size-3" />
    </span>
  )
}

/** A status as a coloured pill with its icon, for the title page's hero. */
export const StatusPill = ({ status, label }: { status: TitleStatus; label: string }) => {
  const { icon, className: colors } = STATUS_ICONS[status]
  return (
    <span className={cn('inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold text-white shadow-sm ring-1', colors)}>
      <FontAwesomeIcon icon={icon} className="size-3" />{label}
    </span>
  )
}

/**
 * A movie or show poster that opens its page. Hovering shows the year, title
 * and overview over the picture; the corners show its type and status.
 */
export const DiscoverPoster = ({ title, className }: { title: DiscoverTitle; className?: string }) => {
  const [failed, setFailed] = useState(false)
  const status = posterStatus(title)
  const statusLabel = status === 'available' ? availabilityLabel(title.availability) ?? 'Available' : requestBadge(title) ?? ''
  return (
    <Link {...appLinks.discoverTitle(title)} aria-label={title.year ? `${title.title} (${title.year})` : title.title}
      className={cn('group block cursor-pointer rounded-lg text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring', className)}>
      <div className="relative aspect-2/3 overflow-hidden rounded-lg bg-accent shadow-md ring-1 ring-border transition-all duration-300 group-hover:scale-105 group-hover:shadow-xl group-hover:ring-foreground/30">
        {title.poster_url && !failed ? (
          <img src={title.poster_url} alt="" className="h-full w-full object-cover" loading="lazy" onError={() => setFailed(true)} />
        ) : (
          <div className="absolute inset-0 flex items-center justify-center text-muted-foreground">
            <FontAwesomeIcon icon={faFilm} className="h-10 w-10" />
          </div>
        )}
        <div className="absolute inset-0 flex flex-col justify-end bg-linear-to-t from-black/95 via-black/75 to-black/40 p-2.5 text-white opacity-0 transition-opacity duration-200 group-hover:opacity-100 group-focus-visible:opacity-100">
          {title.year ? <span className="text-xs font-medium text-white/80">{title.year}</span> : null}
          <span className="line-clamp-3 text-sm font-bold leading-tight">{title.title}</span>
          {title.overview ? <span className="mt-1 line-clamp-5 text-xs leading-snug text-white/80">{title.overview}</span> : null}
        </div>
        <MediaTypeBadge kind={title.media_type} className="absolute left-2 top-2" />
        {status ? <StatusIcon status={status} label={statusLabel} className="absolute right-2 top-2" /> : null}
      </div>
    </Link>
  )
}

/** A poster in a sideways row (Trending, Recommended, …). */
export const DiscoverRowItem = ({ title }: { title: DiscoverTitle }) => <DiscoverPoster title={title} className="account-recent-item py-2" />
