import { Link, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { DiscoverPoster } from '../components/discover/DiscoverPosters'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { Poster } from '../components/library/LibraryOverview'
import { useDiscoverCollection } from '../hooks/useDiscover'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

const plural = (n: number) => `${n} ${n === 1 ? 'movie' : 'movies'}`

/** A movie series from TMDB: its movies in order, with where each already is. */
export const DiscoverCollectionPage = () => {
  const { collectionId } = useParams({ strict: false }) as { collectionId?: string }
  const id = Number(collectionId)
  const valid = Number.isSafeInteger(id) && id > 0 && id <= 2147483648
  const { collection, error, loading } = useDiscoverCollection(valid ? id : null)
  const onServers = collection?.parts.filter((t) => t.availability.length > 0).length ?? 0

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      {!valid || error ? (
        <div className="space-y-4">
          <Button variant="ghost" size="sm" asChild><Link to={appPaths.discover}><FontAwesomeIcon icon={faArrowLeft} />Discover</Link></Button>
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertTitle>This collection can’t be shown</AlertTitle>
            <AlertDescription>{error ? (error as Error).message : 'There is no such collection.'}</AlertDescription>
          </Alert>
        </div>
      ) : loading || !collection ? (
        <>
          <Skeleton className="h-72 w-full rounded-xl" />
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 xl:grid-cols-8">
            {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="aspect-2/3 w-full rounded-lg" />)}
          </div>
        </>
      ) : (
        <>
          <div className="relative overflow-hidden rounded-xl border bg-surface">
            {collection.backdrop_url ? <img src={collection.backdrop_url} alt="" className="absolute inset-0 h-full w-full object-cover opacity-40" /> : null}
            <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
            <div className="relative flex min-h-72 flex-col items-center gap-6 p-6 sm:flex-row sm:items-end sm:p-8">
              <Poster url={collection.poster_url} title={collection.name} className="aspect-2/3 w-36 shrink-0 shadow-lg sm:w-44" />
              <div className="min-w-0 flex-1 space-y-2 text-center sm:text-left">
                <h1 className="text-3xl font-bold wrap-break-word sm:text-4xl">{collection.name}</h1>
                <p className="text-sm text-muted-foreground">{plural(collection.parts.length)}{collection.parts.length ? ` · ${onServers} on your media servers` : ''}</p>
                {collection.overview ? <p className="max-w-3xl text-sm leading-relaxed">{collection.overview}</p> : null}
              </div>
            </div>
          </div>
          <section className="space-y-4">
            <h2 className="text-xl font-semibold">Movies</h2>
            {collection.parts.length ? (
              <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 xl:grid-cols-8">
                {collection.parts.map((t) => <DiscoverPoster key={t.tmdb_id} title={t} />)}
              </div>
            ) : <p className="text-sm text-muted-foreground">TMDB lists no movies in this collection.</p>}
          </section>
          <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
        </>
      )}
    </div>
  )
}

export default DiscoverCollectionPage
