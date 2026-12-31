import { useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faFilm, faTv } from '@fortawesome/free-solid-svg-icons'
import { DiscoverFilters } from './DiscoverFilters'
import { DiscoverPagedGrid } from './DiscoverPagedGrid'
import { FilterButton } from './FilterButton'
import { DiscoverSearchBar } from './DiscoverSearch'
import { useDiscoverBrowse } from '../../hooks/useDiscover'
import { browseSearch, countActiveFilters, type DiscoverBrowseQuery, type DiscoverMediaType } from '../../lib/discover'
import { appPaths } from '../../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

const PAGES = {
  movie: { title: 'Movies', icon: faFilm, path: appPaths.discoverMovies, none: 'TMDB lists no movies right now.' },
  tv: { title: 'TV Shows', icon: faTv, path: appPaths.discoverTvShows, none: 'TMDB lists no TV shows right now.' },
} as const

/** Every movie or TV show TMDB has, sorted and filtered as chosen; both are kept in the address. */
export const DiscoverBrowse = ({ type }: { type: DiscoverMediaType }) => {
  const page = PAGES[type]
  const query = browseSearch(useSearch({ strict: false }) as Record<string, unknown>, type)
  const navigate = useNavigate()
  const { titles, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverBrowse(type, query)
  const [filtering, setFiltering] = useState(false)
  // The dialog is mounted the first time it is opened, and anew each time, so it starts from what the page shows.
  const [opened, setOpened] = useState(0)
  // What is shown is a step Back can undo.
  const show = (next: DiscoverBrowseQuery) => {
    setFiltering(false)
    const search = browseSearch(next, type)
    if (JSON.stringify(search) !== JSON.stringify(query)) void navigate({ to: page.path, search })
  }
  const active = countActiveFilters(query)

  return (
    <div className="space-y-6">
      <div className="flex gap-2">
        <div className="min-w-0 flex-1"><DiscoverSearchBar /></div>
        <FilterButton active={active} onClick={() => { setOpened(opened + 1); setFiltering(true) }} />
      </div>
      <h1 className="flex min-w-0 items-center gap-3 text-2xl font-bold sm:text-3xl">
        <FontAwesomeIcon icon={page.icon} className="size-5 text-muted-foreground" />{page.title}
      </h1>
      {opened ? <DiscoverFilters key={opened} type={type} query={query} open={filtering} onOpenChange={setFiltering} onApply={show} /> : null}
      {error && !titles?.length ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>{page.title} can’t be shown</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : (
        <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} empty={page.none} />
      )}
      <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
    </div>
  )
}
