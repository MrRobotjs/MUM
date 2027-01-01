import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components/common/PageHeader'
import { AllTitles } from '../components/discover/AllTitles'
import { DISCOVER_ROW_ITEM, DiscoverRowItem } from '../components/discover/DiscoverPosters'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { PopularOnStreaming } from '../components/discover/PopularOnStreaming'
import { DiscoverRow } from '../components/discover/DiscoverRow'
import { TMDBNotice, TypedResults } from '../components/discover/TypedResults'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useDiscoverGenre } from '../hooks/useDiscover'
import { useDiscoverSearchInput } from '../hooks/useDiscoverSearchInput'
import { useTypedSearch } from '../hooks/useTypedSearch'
import { GENRE_SEARCH_EXAMPLES } from '../lib/describedTitles'
import { genreFilter, genrePageTitle, genreRowNote, genreSearch, type DiscoverGenreRow, type DiscoverMediaType } from '../lib/discover'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const LISTS = { movie: appPaths.discoverMovies, tv: appPaths.discoverTvShows } as const

type GenrePage = NonNullable<ReturnType<typeof useDiscoverGenre>['page']>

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

/** The genre's rows and everything in it, or what a search inside the genre finds. */
const GenreTitles = ({ type, page }: { type: DiscoverMediaType; page: GenrePage }) => {
  const { id, name } = page.genre
  const title = genrePageTitle(type, name)
  const genre = genreFilter(id)
  const { q, exact } = genreSearch(useSearch({ strict: false }) as Record<string, unknown>)
  const typed = useTypedSearch(type, { ...genre, q, exact }, genre)
  const navigate = useNavigate()
  const input = useDiscoverSearchInput(q, (next) => void navigate({ ...appLinks.discoverGenre(type, id), search: next ? { q: next } : {}, replace: true }), 400)
  const trending = page.rows.find((row) => row.id === 'trending')

  return (
    <div className="space-y-6">
      {/* On a phone the results start at the top of the screen. */}
      <div className={q ? 'hidden md:block' : undefined}>
        <PageHeader title={title} description={`Popular, new and top rated ${type === 'tv' ? 'shows' : 'movies'} to browse and request.`} />
      </div>
      <div className="relative"><DiscoverSearchField {...input} label={`Search ${title}`} examples={GENRE_SEARCH_EXAMPLES[type]} /></div>
      <TypedResults type={type} typed={typed} within={title} onExact={() => void navigate({ ...appLinks.discoverGenre(type, id), search: { q, exact: true } })}
        elsewhere={{ label: type === 'tv' ? 'Search all TV shows' : 'Search all movies', open: () => void navigate({ to: LISTS[type], search: { q, exact } }) }}>
        {typed.understood ? <AllTitles type={type} query={typed.filters} name={title} empty={`No ${title} match.`} /> : (
          <div className="space-y-8">
            {trending ? <GenreRow type={type} row={trending} /> : null}
            <PopularOnStreaming type={type} genre={id} />
            {page.rows.filter((row) => row !== trending).map((row) => <GenreRow key={row.id} type={type} row={row} />)}
            <section aria-labelledby="all-titles" className="space-y-4">
              <div className="flex items-center justify-between gap-3">
                <h2 id="all-titles" className="min-w-0 text-xl font-semibold">All {title}</h2>
                <Button variant="ghost" className="shrink-0" asChild><Link to={LISTS[type]} search={genre} state={{ filtering: true }}>Sort and filter</Link></Button>
              </div>
              <AllTitles type={type} query={genre} name={title} empty={`TMDB lists no ${title} right now.`} />
            </section>
          </div>
        )}
        <TMDBNotice />
      </TypedResults>
    </div>
  )
}

/** One genre's movies or TV shows: what is trending, streaming and new, its smaller styles, the best of them and then all of them. */
export const DiscoverGenrePage = ({ type }: { type: DiscoverMediaType }) => {
  const { genreId = '' } = useParams({ strict: false }) as { genreId?: string }
  const valid = /^[1-9]\d{0,9}$/.test(genreId)
  const { page, error, retry } = useDiscoverGenre(type, valid ? genreId : null)
  useBreadcrumbNames({ title: page?.genre.name })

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

  // Another genre starts with its own search.
  return <GenreTitles key={`${type}/${page.genre.id}`} type={type} page={page} />
}

export default DiscoverGenrePage
