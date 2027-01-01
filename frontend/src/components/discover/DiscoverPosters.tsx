import { useEffect, useState, type ReactNode } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import type { LinkProps } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCompactDisc, faFilm, faUser } from '@fortawesome/free-solid-svg-icons'
import { MEDIA_TYPE_LABELS, availabilityLabel, posterStatus, type DiscoverMediaType, type DiscoverTitle } from '../../lib/discover'
import type { DiscoverAlbum } from '../../lib/music'
import { requestableAlbum, type RequestableTitle } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { useAuth } from '../../contexts/AuthContext'
import { DiscoverLink } from './DiscoverLink'
import { PosterBlockButton, PosterRequestButton } from './PosterActions'
import { AlbumTypeBadge, MediaTypeBadge, StatusIcon, statusAbout } from './StatusBadges'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

/** Poster widths: 9rem, 11rem from medium screens up, in rows and grids alike. */
export const DISCOVER_ROW_ITEM = 'w-36 flex-none snap-start md:w-44'
export const DISCOVER_GRID = 'grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-4 md:grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]'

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
 * A picture that opens its page, lifting on hover, with details over it and
 * badges in its corners. With a caption, a square picture sits above it in a
 * card the size of a poster. Clicks pass through the details to the link, except
 * on their buttons.
 */
const PosterFrame = ({ link, label, picture, pictureName, icon, square, year, title, subtitle, caption, details, corners, onActive, className }: {
  link: LinkProps; label: string; picture: string | null; pictureName: 'poster' | 'cover'; icon: IconDefinition; square?: boolean
  year: number | null; title: string; subtitle?: string; caption?: ReactNode; details?: ReactNode; corners: ReactNode; onActive?: () => void; className?: string
}) => {
  // Little-known titles have no picture; one that fails to load says so instead.
  const fallback = (
    <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 text-muted-foreground">
      <FontAwesomeIcon icon={icon} className="h-10 w-10" />
      <span className="text-xs">{picture ? `${pictureName === 'cover' ? 'Cover' : 'Poster'} unavailable` : `No ${pictureName}`}</span>
    </div>
  )
  const image = picture ? <DiscoverImage key={picture} src={picture} className="h-full w-full object-cover" fallback={fallback} /> : fallback
  return (
    <div className={cn('group text-left', className)} onPointerEnter={onActive} onFocus={onActive}>
      <div className={cn('relative overflow-hidden rounded-lg bg-accent shadow-md ring-1 ring-border transition-all duration-300 group-hover:scale-105 group-hover:shadow-xl group-hover:ring-foreground/30', square ? 'aspect-square' : 'aspect-2/3')}>
        <DiscoverLink {...link} aria-label={label}
          className="absolute inset-0 cursor-pointer rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
          {caption ? (
            <span className="flex h-full flex-col">
              <span className="relative block aspect-square w-full shrink-0 bg-muted">{image}</span>
              {caption}
            </span>
          ) : image}
        </DiscoverLink>
        <div className={cn('pointer-events-none absolute inset-0 flex flex-col justify-end bg-linear-to-t from-black/95 via-black/75 to-black/40 p-2.5 text-white', ON_HOVER)}>
          {year ? <span className="text-xs font-medium text-white/80">{year}</span> : null}
          <span className="line-clamp-3 text-sm font-bold leading-tight">{title}</span>
          {subtitle ? <span className="mt-1 line-clamp-2 text-xs leading-snug text-white/80">{subtitle}</span> : null}
          {details}
        </div>
        {corners}
      </div>
    </div>
  )
}

/** The right corner: the title's status, which gives way on hover to the
 * block button of people with Block Titles. */
const StatusCorner = ({ title, active }: { title: RequestableTitle; active: boolean }) => {
  const canBlock = useAuth().hasPermission('block_titles')
  const status = posterStatus(title)
  const label = (status === 'available' ? availabilityLabel(title.availability) : null) ?? (status === 'blocked' ? 'Blocked from requests' : status ? statusAbout(status) ?? 'Available' : '')
  return (
    <>
      {status ? <StatusIcon status={status} label={label} className={cn('absolute right-2 top-2', canBlock && 'transition-opacity duration-200 group-hover:opacity-0 group-focus-within:opacity-0')} /> : null}
      {canBlock && active ? <PosterBlockButton title={title} className={cn('absolute right-1.5 top-1.5', ON_HOVER)} /> : null}
    </>
  )
}

/**
 * A movie or show poster that opens its page. Hovering shows the year, title
 * and overview over the picture with a Request button when it can be asked
 * for; administrators also get a corner button to block or unblock it. The
 * corners show its type and status.
 */
export const DiscoverPoster = ({ title, className }: { title: DiscoverTitle; className?: string }) => {
  // The buttons' hooks start with the first hover or focus, not for every poster on the page.
  const [active, setActive] = useState(false)
  return (
    <PosterFrame link={appLinks.discoverTitle(title)} label={title.year ? `${title.title} (${title.year})` : title.title} picture={title.poster_url} pictureName="poster" icon={faFilm}
      year={title.year} title={title.title} onActive={() => setActive(true)} className={className}
      details={
        <>
          {title.overview ? <span className="mt-1 line-clamp-5 text-xs leading-snug text-white/80">{title.overview}</span> : null}
          {active ? <PosterRequestButton title={title} /> : null}
        </>
      }
      corners={
        <>
          <MediaTypeBadge kind={title.media_type} className="pointer-events-none absolute left-2 top-2 shadow-sm" />
          <StatusCorner title={title} active={active} />
        </>
      } />
  )
}

// The space a square cover leaves in a card the size of a poster.
const ALBUM_CAPTION = 'flex min-h-0 flex-1 flex-col justify-center px-3 text-sm leading-tight'

/** An album's cover that opens its page, square but otherwise like a poster.
 * Among posters it is captioned instead: a card of their size with its name,
 * artist and year under the cover. */
export const AlbumCover = ({ album, captioned, className }: { album: DiscoverAlbum; captioned?: boolean; className?: string }) => {
  const [active, setActive] = useState(false)
  const title = requestableAlbum(album)
  return (
    <PosterFrame link={appLinks.discoverAlbum(album.id)} label={`${album.title} by ${album.artist}${album.year ? ` (${album.year})` : ''}`} picture={album.cover_url} pictureName="cover" icon={faCompactDisc} square={!captioned}
      caption={captioned ? (
        <span className={ALBUM_CAPTION}>
          <span className="truncate font-semibold">{album.title}</span>
          <span className="truncate text-muted-foreground">{album.artist}</span>
          {album.year ? <span className="text-muted-foreground">{album.year}</span> : null}
        </span>
      ) : undefined}
      year={album.year} title={album.title} subtitle={album.artist} onActive={() => setActive(true)} className={className}
      details={active ? <PosterRequestButton title={title} /> : null}
      corners={
        <>
          <AlbumTypeBadge type={album.type} className="pointer-events-none absolute left-2 top-2 shadow-sm" />
          <StatusCorner title={title} active={active} />
        </>
      } />
  )
}

/** Holds the place of an album still being searched for. */
export const AlbumLoadingCard = () => (
  <div data-slot="album-loading" aria-hidden="true" className="flex aspect-2/3 flex-col overflow-hidden rounded-lg bg-accent shadow-md ring-1 ring-border">
    <div className="flex aspect-square w-full shrink-0 items-center justify-center bg-muted"><Spinner className="size-5 text-muted-foreground" /></div>
    <div className={cn(ALBUM_CAPTION, 'gap-2')}>
      <Skeleton className="h-2.5 w-3/4 rounded-full bg-muted-foreground/25" />
      <Skeleton className="h-2.5 w-1/2 rounded-full bg-muted-foreground/15" />
    </div>
  </div>
)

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
  // Music artists and people an Arr app names have no TMDB page to open.
  return personId > 0
    ? <DiscoverLink {...appLinks.discoverPerson(personId)} className={cn('group block rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring', className)} title={role ? `${name} · ${role}` : name}>{card}</DiscoverLink>
    : <div className={cn('group', className)} title={role ? `${name} · ${role}` : name}>{card}</div>
}
