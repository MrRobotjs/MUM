import { useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../common/PageHeader'
import { BrowseByGenre } from './BrowseByGenre'
import { DiscoverFilters } from './DiscoverFilters'
import { DiscoverPagedGrid } from './DiscoverPagedGrid'
import { FilterButton } from './FilterButton'
import { DiscoverSearchField } from './DiscoverSearch'
import { PopularOnStreaming } from './PopularOnStreaming'
import { useDiscoverBrowse, useDiscoverSearchPages, useTopicKeyword } from '../../hooks/useDiscover'
import { useDiscoverSearchInput } from '../../hooks/useDiscoverSearchInput'
import { describeTitles, mergeFilters, SEARCH_EXAMPLES } from '../../lib/describedTitles'
import { browseSearch, countActiveFilters, searchableFilters, withoutSearchableFilters, type DiscoverBrowseQuery, type DiscoverMediaType } from '../../lib/discover'
import { appPaths } from '../../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

const PAGES = {
  movie: { title: 'Movies', description: 'Browse and search movies, see whether a media server already has them and request what’s missing.', search: 'Search movies', path: appPaths.discoverMovies, none: 'TMDB lists no movies right now.', noMatch: 'No movies match.' },
  tv: { title: 'TV Shows', description: 'Browse and search TV shows, see whether a media server already has them and request what’s missing.', search: 'Search TV shows', path: appPaths.discoverTvShows, none: 'TMDB lists no TV shows right now.', noMatch: 'No TV shows match.' },
} as const

const TMDBNotice = () => <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>

/** Everything TMDB has, sorted and filtered. */
const BrowseList = ({ type, query }: { type: DiscoverMediaType; query: DiscoverBrowseQuery }) => {
  const { titles, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverBrowse(type, query)
  return (
    <>
      {/* Filters are for finding something in the whole list, so it moves to the top. */}
      {!countActiveFilters(query) ? (
        <>
          <BrowseByGenre type={type} />
          <PopularOnStreaming type={type} />
          <h2 className="text-xl font-semibold">{type === 'movie' ? 'All movies' : 'All TV shows'}</h2>
        </>
      ) : null}
      {error && !titles?.length ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>{PAGES[type].title} can’t be shown</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : (
        <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} empty={countActiveFilters(query) ? PAGES[type].noMatch : PAGES[type].none} />
      )}
      <TMDBNotice />
    </>
  )
}

// TMDB's search answers in pages of this many.
const SEARCH_PAGE = 20

/** What a search finds among the page's movies or TV shows, narrowed by the filters it can use. */
const FoundTitles = ({ type, q, filters, onClearFilters }: { type: DiscoverMediaType; q: string; filters: DiscoverBrowseQuery; onClearFilters?: () => void }) => {
  const { titles, few, searchedPages, source, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverSearchPages(q, type, filters)
  const nothing = !countActiveFilters(filters) ? `Nothing found for “${q}”.` : (
    <span className="flex flex-col items-start gap-3">
      {hasMore ? `None of the ${searchedPages * SEARCH_PAGE} closest results for “${q}” match your filters.` : `Nothing found for “${q}” with your filters.`}
      <span className="flex flex-wrap gap-2">
        {onClearFilters ? <Button variant="outline" onClick={onClearFilters}>Clear filters</Button> : null}
        {hasMore ? <Button variant="outline" onClick={error ? retry : loadMore} disabled={loadingMore}>{loadingMore ? <Spinner className="size-4" /> : null}Keep looking</Button> : null}
      </span>
      {error ? <span className="text-destructive">{(error as Error).message}</span> : null}
    </span>
  )
  return (
    <>
      {error && !loading && !titles ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Search failed</AlertTitle>
          <AlertDescription>
            {(error as Error).message}
            <Button variant="outline" size="sm" className="mt-2" onClick={retry}>Try again</Button>
          </AlertDescription>
        </Alert>
      ) : (
        <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} byHand={few} empty={nothing} />
      )}
      {source === 'tmdb' ? <TMDBNotice /> : null}
      {source === 'arr' ? <p className="border-t pt-4 text-xs text-muted-foreground">These come from your Arr apps because TMDB isn’t available.</p> : null}
    </>
  )
}

/** Every movie or TV show TMDB has, sorted and filtered as chosen, or searched; all of it is kept in the address. */
export const DiscoverBrowse = ({ type }: { type: DiscoverMediaType }) => {
  const page = PAGES[type]
  const query = browseSearch(useSearch({ strict: false }) as Record<string, unknown>, type)
  const navigate = useNavigate()
  const [filtering, setFiltering] = useState(false)
  // The dialog is mounted the first time it is opened, and anew each time, so it starts from what the page shows.
  const [opened, setOpened] = useState(0)
  const input = useDiscoverSearchInput(query.q, (q) => void navigate({ to: page.path, search: browseSearch({ ...query, q, exact: undefined }, type), replace: true }), 400)
  // Words such as "80s horror" stand for filters, which show more than a search for a title with them in it.
  const described = query.q && !query.exact ? describeTitles(query.q, type) : null
  const topic = useTopicKeyword(described?.topic)
  const understood = described && !(described.topic && topic === null) ? described : null
  const filters = understood ? mergeFilters(query, { ...understood.filters, ...(topic ? { keywords: [topic] } : {}) }) : query
  const searchedFor = understood ? understood.name : query.q
  const lookingUp = Boolean(understood?.topic && topic === undefined)
  // What is shown is a step Back can undo.
  const show = (next: DiscoverBrowseQuery) => {
    setFiltering(false)
    const search = browseSearch(next, type)
    if (JSON.stringify(search) !== JSON.stringify(query)) void navigate({ to: page.path, search })
  }

  return (
    <div className="space-y-6">
      {/* On a phone the results start at the top of the screen. */}
      <div className={query.q ? 'hidden md:block' : undefined}>
        <PageHeader title={page.title} description={page.description} />
      </div>
      <div className="relative flex gap-2">
        <div className="min-w-0 flex-1"><DiscoverSearchField {...input} label={page.search} examples={SEARCH_EXAMPLES[type]} /></div>
        {/* A search uses only some of the filters; the others are back once it is cleared. */}
        <FilterButton active={countActiveFilters(searchedFor ? searchableFilters(query) : query)} onClick={() => { setOpened(opened + 1); setFiltering(true) }} />
      </div>
      {opened ? <DiscoverFilters key={opened} type={type} query={query} searching={Boolean(searchedFor)} open={filtering} onOpenChange={setFiltering} onApply={show} /> : null}
      {understood ? (
        <p role="status" className="text-sm text-muted-foreground">
          Understood as {understood.name ? `“${understood.name}”, ` : ''}{understood.parts.join(', ')}.{' '}
          <button type="button" className="font-medium text-foreground underline underline-offset-4" onClick={() => show({ ...query, exact: true })}>Search for these exact words</button>
        </p>
      ) : null}
      {searchedFor ? <FoundTitles type={type} q={searchedFor} filters={searchableFilters(filters)} onClearFilters={countActiveFilters(searchableFilters(query)) ? () => show(withoutSearchableFilters(query)) : undefined} />
        : lookingUp ? <DiscoverPagedGrid titles={undefined} loading loadingMore={false} hasMore={false} loadMore={() => {}} retry={() => {}} empty={null} />
        : <BrowseList type={type} query={filters} />}
    </div>
  )
}
