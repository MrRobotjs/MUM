import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDown, faBan, faCheck, faClock, faFilm, faMinus, faUser } from '@fortawesome/free-solid-svg-icons'
import { MEDIA_TYPE_LABELS, availabilityLabel, posterStatus, type DiscoverMediaType, type DiscoverTitle } from '../../lib/discover'
import { requestBadge } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { useAuth } from '../../contexts/AuthContext'
import { PosterBlockButton, PosterRequestButton } from './PosterActions'
import { cn } from '@/lib/utils'

/** Poster widths: 9rem, 11rem from medium screens up, in rows and grids alike. */
export const DISCOVER_ROW_ITEM = 'w-36 flex-none snap-start md:w-44'
export const DISCOVER_GRID = 'grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-4 md:grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]'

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
  blocked: { icon: faBan, className: 'bg-red-500 ring-red-300' },
} as const

export type TitleStatus = keyof typeof STATUS_ICONS

/** A round status mark: a tick when a media server has it, a minus for some
 * seasons, a yellow clock while a request waits, an arrow once approved and a
 * red ban, which only administrators see, when it's blocked from requests. */
export const StatusIcon = ({ status, label, className }: { status: TitleStatus; label: string; className?: string }) => {
  const { icon, className: colors } = STATUS_ICONS[status]
  return (
    <span role="img" aria-label={label} title={label} className={cn('flex size-5 items-center justify-center rounded-full text-white shadow-sm ring-1 md:size-6', colors, className)}>
      <FontAwesomeIcon icon={icon} className="size-3.5 md:size-4" />
    </span>
  )
}

/** A status as a coloured pill with its icon, for the title page's hero. */
export const StatusPill = ({ status, label }: { status: TitleStatus; label: string }) => {
  const { icon, className: colors } = STATUS_ICONS[status]
  return (
    <span className={cn('inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-sm font-semibold text-white shadow-sm ring-1', colors)}>
      <FontAwesomeIcon icon={icon} className="size-3.5" />{label}
    </span>
  )
}

const POSTER_RETRY_DELAYS = [600, 1500, 3000]

/**
 * Loads a Discover image with a loading shimmer and bounded retries so a
 * transient proxy burst does not leave a poster stuck on its fallback icon.
 */
const DiscoverImage = ({ src, className, fallback }: { src: string; className?: string; fallback: React.ReactNode }) => {
  const [attempt, setAttempt] = useState(0)
  const [loaded, setLoaded] = useState(false)
  const [retrying, setRetrying] = useState(false)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!retrying) return
    const delay = POSTER_RETRY_DELAYS[attempt]
    if (delay === undefined) return
    const timer = window.setTimeout(() => {
      setAttempt((n) => n + 1)
      setRetrying(false)
    }, delay)
    return () => window.clearTimeout(timer)
  }, [retrying, attempt])

  if (failed) return <>{fallback}</>

  return (
    <>
      {!loaded ? <div className="absolute inset-0 animate-pulse bg-muted/60" /> : null}
      {!retrying ? (
        <img
          key={attempt}
          src={src}
          alt=""
          className={cn(className, 'transition-opacity duration-200', loaded ? 'opacity-100' : 'opacity-0')}
          loading="lazy"
          onLoad={() => setLoaded(true)}
          onError={() => {
            setLoaded(false)
            if (attempt < POSTER_RETRY_DELAYS.length) {
              setRetrying(true)
            } else {
              setFailed(true)
            }
          }}
        />
      ) : null}
    </>
  )
}

// Hover controls: hidden, and out of reach of clicks and Tab, until the poster is hovered or focused.
const ON_HOVER = 'invisible opacity-0 transition-[opacity,visibility] duration-200 group-hover:visible group-hover:opacity-100 group-focus-within:visible group-focus-within:opacity-100'

/**
 * A movie or show poster that opens its page. Hovering shows the year, title
 * and overview over the picture with a Request button when it can be asked
 * for; administrators also get a corner button to block or unblock it. The
 * corners show its type and status.
 */
export const DiscoverPoster = ({ title, className }: { title: DiscoverTitle; className?: string }) => {
  const { isAdministrator } = useAuth()
  // The buttons' hooks start with the first hover or focus, not for every poster on the page.
  const [active, setActive] = useState(false)
  const status = posterStatus(title)
  const statusLabel = status === 'available' ? availabilityLabel(title.availability) ?? 'Available' : status === 'blocked' ? 'Blocked from requests' : requestBadge(title) ?? ''
  // TMDB has no poster for some little-known titles; one that fails to load says so instead.
  const fallback = (
    <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 text-muted-foreground">
      <FontAwesomeIcon icon={faFilm} className="h-10 w-10" />
      <span className="text-xs">{title.poster_url ? 'Poster unavailable' : 'No poster'}</span>
    </div>
  )
  return (
    <div className={cn('group text-left', className)} onPointerEnter={() => setActive(true)} onFocus={() => setActive(true)}>
      <div className="relative aspect-2/3 overflow-hidden rounded-lg bg-accent shadow-md ring-1 ring-border transition-all duration-300 group-hover:scale-105 group-hover:shadow-xl group-hover:ring-foreground/30">
        <Link {...appLinks.discoverTitle(title)} aria-label={title.year ? `${title.title} (${title.year})` : title.title}
          className="absolute inset-0 cursor-pointer rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
          {title.poster_url ? (
            <DiscoverImage key={title.poster_url} src={title.poster_url} className="h-full w-full object-cover" fallback={fallback} />
          ) : fallback}
        </Link>
        {/* Clicks pass through the overlay to the poster's link, except on its buttons. */}
        <div className={cn('pointer-events-none absolute inset-0 flex flex-col justify-end bg-linear-to-t from-black/95 via-black/75 to-black/40 p-2.5 text-white', ON_HOVER)}>
          {title.year ? <span className="text-xs font-medium text-white/80">{title.year}</span> : null}
          <span className="line-clamp-3 text-sm font-bold leading-tight">{title.title}</span>
          {title.overview ? <span className="mt-1 line-clamp-5 text-xs leading-snug text-white/80">{title.overview}</span> : null}
          {active ? <PosterRequestButton title={title} /> : null}
        </div>
        <MediaTypeBadge kind={title.media_type} className="pointer-events-none absolute left-2 top-2" />
        {status ? <StatusIcon status={status} label={statusLabel} className={cn('absolute right-2 top-2', isAdministrator && 'transition-opacity duration-200 group-hover:opacity-0 group-focus-within:opacity-0')} /> : null}
        {isAdministrator && active ? <PosterBlockButton title={title} className={cn('absolute right-1.5 top-1.5', ON_HOVER)} /> : null}
      </div>
    </div>
  )
}

/** A poster in a sideways row (Trending, Recommended, …). */
export const DiscoverRowItem = ({ title }: { title: DiscoverTitle }) => <DiscoverPoster title={title} className={cn(DISCOVER_ROW_ITEM, 'py-2')} />

/** A cast or crew member as a card: round photo, name and their part or job.
 * Hovering lifts the card like a poster. */
export const PersonCard = ({ personId, name, role, photo, className }: { personId: number; name: string; role: string; photo: string | null; className?: string }) => {
  const fallback = <FontAwesomeIcon icon={faUser} className="text-5xl text-muted-foreground/50" />
  const card = (
    <>
      <div className="flex aspect-2/3 flex-col items-center overflow-hidden rounded-xl border bg-linear-to-b from-surface to-accent/60 px-3 pt-4 text-center shadow-sm transition-all duration-300 group-hover:scale-105 group-hover:border-foreground/30 group-hover:bg-accent group-hover:shadow-xl">
        <div className="relative flex aspect-square w-3/4 shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted/40 ring-1 ring-border">
          {photo ? <DiscoverImage key={photo} src={photo} className="h-full w-full object-cover" fallback={fallback} /> : fallback}
        </div>
        <div className="mt-3 w-full truncate text-sm font-bold md:text-base">{name}</div>
        {role ? <div className="line-clamp-2 w-full text-xs text-muted-foreground md:text-sm">{role}</div> : null}
      </div>
    </>
  )
  // People from Radarr or Sonarr have no TMDB page to open.
  return personId > 0
    ? <Link {...appLinks.discoverPerson(personId)} className={cn('group block rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring', className)} title={role ? `${name} · ${role}` : name}>{card}</Link>
    : <div className={cn('group', className)} title={role ? `${name} · ${role}` : name}>{card}</div>
}
