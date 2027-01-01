import { useEffect, useState } from 'react'
import { useLocation, useNavigate, useSearch } from '@tanstack/react-router'
import { PageHeader } from '../common/PageHeader'
import { AllTitles } from './AllTitles'
import { BestNewReleases } from './BestNewReleases'
import { BrowseByGenre } from './BrowseByGenre'
import { DiscoverFilters } from './DiscoverFilters'
import { FilterButton } from './FilterButton'
import { DiscoverSearchField } from './DiscoverSearch'
import { PopularOnStreaming } from './PopularOnStreaming'
import { TMDBNotice, TypedResults } from './TypedResults'
import { useDiscoverSearchInput } from '../../hooks/useDiscoverSearchInput'
import { useTypedSearch } from '../../hooks/useTypedSearch'
import { SEARCH_EXAMPLES } from '../../lib/describedTitles'
import { browseSearch, countActiveFilters, searchableFilters, withoutSearchableFilters, type DiscoverBrowseQuery, type DiscoverMediaType } from '../../lib/discover'
import { appPaths } from '../../router/appLinks'

const PAGES = {
  movie: { title: 'Movies', description: 'Browse and search movies, see whether a media server already has them and request what’s missing.', search: 'Search movies', path: appPaths.discoverMovies, none: 'TMDB lists no movies right now.', noMatch: 'No movies match.' },
  tv: { title: 'TV Shows', description: 'Browse and search TV shows, see whether a media server already has them and request what’s missing.', search: 'Search TV shows', path: appPaths.discoverTvShows, none: 'TMDB lists no TV shows right now.', noMatch: 'No TV shows match.' },
} as const

/** Everything TMDB has, sorted and filtered. */
const BrowseList = ({ type, query }: { type: DiscoverMediaType; query: DiscoverBrowseQuery }) => {
  return (
    <>
      {/* Filters are for finding something in the whole list, so it moves to the top. */}
      {!countActiveFilters(query) ? (
        <>
          <BrowseByGenre type={type} />
          <PopularOnStreaming type={type} />
          <BestNewReleases type={type} />
          <h2 className="text-xl font-semibold">{type === 'movie' ? 'All movies' : 'All TV shows'}</h2>
        </>
      ) : null}
      <AllTitles type={type} query={query} name={PAGES[type].title} empty={countActiveFilters(query) ? PAGES[type].noMatch : PAGES[type].none} />
      <TMDBNotice />
    </>
  )
}

/** Every movie or TV show TMDB has, sorted and filtered as chosen, or searched; all of it is kept in the address. */
export const DiscoverBrowse = ({ type }: { type: DiscoverMediaType }) => {
  const page = PAGES[type]
  const query = browseSearch(useSearch({ strict: false }) as Record<string, unknown>, type)
  const navigate = useNavigate()
  // A link such as a genre's Sort and filter opens the page with the dialog already open.
  const openFilters = useLocation({ select: (location) => location.state.filtering === true })
  const typing = useLocation({ select: (location) => location.state.searching === true })
  const [filtering, setFiltering] = useState(openFilters)
  // The dialog is mounted the first time it is opened, and anew each time, so it starts from what the page shows.
  const [opened, setOpened] = useState(openFilters ? 1 : 0)
  // Only on arriving: Back and a reload show the page without it.
  useEffect(() => {
    if (openFilters) void navigate({ to: page.path, search: true, replace: true, resetScroll: false })
  }, [openFilters, navigate, page.path])
  const input = useDiscoverSearchInput(query.q, (q) => void navigate({ to: page.path, search: browseSearch({ ...query, q, exact: undefined }, type), replace: true }), 400)
  const typed = useTypedSearch(type, query)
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
        <div className="min-w-0 flex-1"><DiscoverSearchField {...input} autoFocus={typing} label={page.search} examples={SEARCH_EXAMPLES[type]} /></div>
        {/* A search uses only some of the filters; the others are back once it is cleared. */}
        <FilterButton active={countActiveFilters(typed.name ? searchableFilters(query) : query)} onClick={() => { setOpened(opened + 1); setFiltering(true) }} />
      </div>
      {opened ? <DiscoverFilters key={opened} type={type} query={query} searching={Boolean(typed.name)} open={filtering} onOpenChange={setFiltering} onApply={show} /> : null}
      <TypedResults type={type} typed={typed} onExact={() => show({ ...query, exact: true })} elsewhere={countActiveFilters(searchableFilters(query)) ? { label: 'Clear filters', open: () => show(withoutSearchableFilters(query)) } : undefined}>
        <BrowseList type={type} query={typed.filters} />
      </TypedResults>
    </div>
  )
}
