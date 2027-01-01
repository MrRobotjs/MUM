import { Link, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { DISCOVER_GRID, PersonCard } from '../components/discover/DiscoverPosters'
import { DiscoverLink } from '../components/discover/DiscoverLink'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { Poster } from '../components/library/LibraryOverview'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useDiscoverDetails } from '../hooks/useDiscover'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

/** A movie's or show's whole cast or crew, opened from its title page. */
export const DiscoverCreditsPage = () => {
  const { mediaType, tmdbId, part } = useParams({ strict: false }) as { mediaType?: string; tmdbId?: string; part?: string }
  const { tvdb } = useSearch({ strict: false }) as { tvdb?: number }
  const id = Number(tmdbId)
  const valid = (mediaType === 'movie' || mediaType === 'tv') && (part === 'cast' || part === 'crew') && Number.isSafeInteger(id) && id > 0 && id <= 2147483648
  // The same request as the title page, so coming from it needs no new fetch.
  const { details, error, loading } = useDiscoverDetails(valid ? { media_type: mediaType, tmdb_id: id, tvdb_id: tvdb } : null)
  useBreadcrumbNames({ title: details?.title })
  const heading = part === 'cast' ? 'Full cast' : 'Full crew'
  const people = !details ? [] : part === 'cast'
    ? details.cast.map((c) => ({ key: `${c.name}|${c.character}`, id: c.id, name: c.name, role: c.character, photo: c.profile_url }))
    : details.crew.map((c) => ({ key: `${c.name}|${c.job}`, id: c.id, name: c.name, role: c.job, photo: c.profile_url }))

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      {!valid || error ? (
        <div className="space-y-4">
          <Button variant="ghost" size="sm" asChild><Link to={appPaths.discover}><FontAwesomeIcon icon={faArrowLeft} />Discover</Link></Button>
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertTitle>This list can’t be shown</AlertTitle>
            <AlertDescription>{error ? (error as Error).message : 'There is no such page.'}</AlertDescription>
          </Alert>
        </div>
      ) : loading || !details ? (
        <>
          <Skeleton className="h-24 w-full rounded-xl" />
          <div className={DISCOVER_GRID}>{Array.from({ length: 12 }).map((_, i) => <Skeleton key={i} className="aspect-2/3 w-full rounded-lg" />)}</div>
        </>
      ) : (
        <>
          <div className="flex items-center gap-4">
            <Poster url={details.poster_url} title={details.title} className="aspect-2/3 w-16 shrink-0 shadow-md" />
            <div className="min-w-0 space-y-1">
              <h1 className="text-2xl font-bold wrap-break-word sm:text-3xl">{heading}</h1>
              <DiscoverLink {...appLinks.discoverTitle(details)} className="text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
                {details.title}{details.year ? ` (${details.year})` : ''}
              </DiscoverLink>
            </div>
          </div>
          {people.length ? (
            <div className={DISCOVER_GRID}>
              {people.map((p) => <PersonCard key={p.key} personId={p.id} name={p.name} role={p.role} photo={p.photo} />)}
            </div>
          ) : <p className="text-sm text-muted-foreground">{part === 'cast' ? 'No cast is listed for this title.' : 'No crew is listed for this title.'}</p>}
          {details.source === 'tmdb' ? <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p> : null}
        </>
      )}
    </div>
  )
}

export default DiscoverCreditsPage
