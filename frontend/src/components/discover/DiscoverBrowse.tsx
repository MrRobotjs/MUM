import { useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDownWideShort, faCircleExclamation, faFilm, faFilter, faTv } from '@fortawesome/free-solid-svg-icons'
import { DiscoverFilters } from './DiscoverFilters'
import { DiscoverPagedGrid } from './DiscoverPagedGrid'
import { DiscoverSearchBar } from './DiscoverSearch'
import { useDiscoverBrowse } from '../../hooks/useDiscover'
import { browseSearch, browseSorts, countActiveFilters, type DiscoverBrowseQuery, type DiscoverMediaType } from '../../lib/discover'
import { activeFiltersLabel } from '../../lib/activeFilters'
import { appPaths } from '../../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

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
  // The panel and its lookups are mounted the first time it is opened.
  const [opened, setOpened] = useState(false)
  const sort = query.sort ?? 'popularity-desc'
  // A new sort is a step Back can undo; filters replace the address as they change.
  const show = (next: DiscoverBrowseQuery, replace: boolean) => navigate({ to: page.path, search: browseSearch(next, type), replace })
  const choose = (next: string) => show({ ...query, sort: next === 'popularity-desc' ? undefined : next as DiscoverBrowseQuery['sort'] }, false)
  const active = countActiveFilters(query)

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="flex min-w-0 items-center gap-3 text-2xl font-bold sm:text-3xl">
          <FontAwesomeIcon icon={page.icon} className="size-5 text-muted-foreground" />{page.title}
        </h1>
        <div className="flex flex-wrap items-center gap-2">
          <FontAwesomeIcon icon={faArrowDownWideShort} className="text-muted-foreground" aria-hidden="true" />
          <Select value={sort} onValueChange={choose}>
            <SelectTrigger className="w-60" aria-label="Sort by"><SelectValue /></SelectTrigger>
            <SelectContent>
              {browseSorts(type).map((s) => <SelectItem key={s.id} value={s.id}>{s.label}</SelectItem>)}
            </SelectContent>
          </Select>
          <Button variant="outline" onClick={() => { setOpened(true); setFiltering(true) }}>
            <FontAwesomeIcon icon={faFilter} />{activeFiltersLabel(active)}
          </Button>
        </div>
      </div>
      {opened ? <DiscoverFilters type={type} query={query} open={filtering} onOpenChange={setFiltering} onChange={(next) => show(next, true)} /> : null}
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
