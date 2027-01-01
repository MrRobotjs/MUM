import { Link, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components/common/PageHeader'
import { AllTitles } from '../components/discover/AllTitles'
import { DISCOVER_ROW_ITEM, DiscoverRowItem } from '../components/discover/DiscoverPosters'
import { PopularOnStreaming } from '../components/discover/PopularOnStreaming'
import { DiscoverRow } from '../components/discover/DiscoverRow'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useDiscoverGenre } from '../hooks/useDiscover'
import { genreFilter, genrePageTitle, genreRowNote, type DiscoverGenreRow, type DiscoverMediaType } from '../lib/discover'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const LISTS = { movie: appPaths.discoverMovies, tv: appPaths.discoverTvShows } as const

const GenreRow = ({ type, row }: { type: DiscoverMediaType; row: DiscoverGenreRow }) => (
  <DiscoverRow title={row.title} description={genreRowNote(type, row.id)} all={row.browse ? { to: LISTS[type], search: row.browse } : undefined}>
    {row.results.map((title) => <DiscoverRowItem key={title.tmdb_id} title={title} />)}
  </DiscoverRow>
)

const LoadingRow = () => (
  <div className="space-y-4" aria-hidden>
    <Skeleton className="h-7 w-48" />
    <div className="flex gap-3 overflow-hidden">{Array.from({ length: 10 }, (_, i) => <Skeleton key={i} className={cn(DISCOVER_ROW_ITEM, 'aspect-2/3 rounded-lg')} />)}</div>
  </div>
)

/** One genre's movies or TV shows: what is trending, streaming and new, its smaller styles, the best of them and then all of them. */
export const DiscoverGenrePage = ({ type }: { type: DiscoverMediaType }) => {
  const { genreId = '' } = useParams({ strict: false }) as { genreId?: string }
  const valid = /^[1-9]\d{0,9}$/.test(genreId)
  const { page, error, retry } = useDiscoverGenre(type, valid ? genreId : null)
  useBreadcrumbNames({ title: page?.genre.name })
  const title = page ? genrePageTitle(type, page.genre.name) : ''
  const trending = page?.rows.find((row) => row.id === 'trending')

  if (!valid || (error && !page)) {
    return (
      <Alert variant="destructive">
        <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
        <AlertTitle>This genre can’t be shown</AlertTitle>
        <AlertDescription>
          {error ? (error as Error).message : 'There is no such genre.'}
          <span className="mt-2 flex flex-wrap gap-2">
            {error ? <Button variant="outline" size="sm" onClick={retry}>Try again</Button> : null}
            <Button variant="outline" size="sm" asChild><Link to={LISTS[type]}>{type === 'tv' ? 'All TV shows' : 'All movies'}</Link></Button>
          </span>
        </AlertDescription>
      </Alert>
    )
  }
  if (!page) return <div role="status" aria-label="Loading the genre" className="space-y-8"><Skeleton className="h-10 w-72" /><LoadingRow /><LoadingRow /></div>

  return (
    <div className="space-y-8">
      <PageHeader title={title} description={`Popular, new and top rated ${type === 'tv' ? 'shows' : 'movies'} to browse and request.`} />
      {trending ? <GenreRow type={type} row={trending} /> : null}
      <PopularOnStreaming type={type} genre={page.genre.id} />
      {page.rows.filter((row) => row !== trending).map((row) => <GenreRow key={row.id} type={type} row={row} />)}
      <section aria-labelledby="all-titles" className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <h2 id="all-titles" className="min-w-0 text-xl font-semibold">All {title}</h2>
          <Button variant="ghost" className="shrink-0" asChild><Link to={LISTS[type]} search={genreFilter(page.genre.id)} state={{ filtering: true }}>Sort and filter</Link></Button>
        </div>
        <AllTitles type={type} query={genreFilter(page.genre.id)} name={title} empty={`TMDB lists no ${title} right now.`} />
      </section>
      <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
    </div>
  )
}

export default DiscoverGenrePage
