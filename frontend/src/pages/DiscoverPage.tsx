import { useEffect, useEffectEvent, useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronLeft, faChevronRight, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { DISCOVER_GRID, DiscoverPoster, DiscoverRowItem } from '../components/discover/DiscoverPosters'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { DISCOVER_LIST_ICONS } from '../components/discover/DiscoverPagedGrid'
import { MyRequests } from '../components/discover/MyRequests'
import { IssueList } from '../components/discover/IssueList'
import { useDiscoverList, useDiscoverSearch } from '../hooks/useDiscover'
import { DISCOVER_LISTS, searchText, type DiscoverListId } from '../lib/discover'
import { PosterCarousel } from '../components/library/LibraryOverview'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useDiscoverFeature } from '../hooks/useDiscoverFeature'

/** One row of posters from a TMDB list; hidden when the list can't be loaded. */
const DiscoverRow = ({ list }: { list: typeof DISCOVER_LISTS[number] }) => {
  const { titles, error } = useDiscoverList(list.id as DiscoverListId)
  if (error || (titles && titles.length === 0)) return null
  return (
    <PosterCarousel icon={DISCOVER_LIST_ICONS[list.id]} title={list.title} label={list.title.toLowerCase()} to={appLinks.discoverList(list.id)}
      empty={!titles ? <p className="text-sm text-muted-foreground">Loading…</p> : undefined}>
      {titles?.map((title) => <DiscoverRowItem key={`${title.media_type}-${title.tmdb_id}`} title={title} />)}
    </PosterCarousel>
  )
}

/**
 * Discover: search for movies and shows, see which media servers already have
 * them and request what's missing. Open to every signed-in account; requests
 * need the Request Movies or Request Series permission.
 */
export const DiscoverPage = () => {
  const { q } = useSearch({ strict: false }) as { q?: string }
  const navigate = useNavigate()
  const query = q ? searchText(q) : null
  const [input, setInput] = useState(q ?? '')
  const [seen, setSeen] = useState(q)
  // Back and Forward change the search in the address; the box follows.
  if (seen !== q) {
    setSeen(q)
    if (searchText(input) !== query) setInput(q ?? '')
  }
  // A new search starts on its first page.
  const [paged, setPaged] = useState({ query, page: 1 })
  const page = paged.query === query ? paged.page : 1
  const setPage = (next: (current: number) => number) => setPaged({ query, page: next(page) })
  const [tab, setTab] = useState<'discover' | 'requests' | 'issues'>('discover')
  // Everyone may have requests to look at, including ones of a media type
  // that has since been turned off.
  const feature = useDiscoverFeature()
  const { search, error, loading } = useDiscoverSearch(query, page)
  // The rows share their requests with this one; without TMDB they all fail.
  const trending = useDiscoverList('trending')
  const browsing = !query && !trending.error

  const runSearch = (text: string) => {
    const next = searchText(text)
    if (next !== query) void navigate({ to: appPaths.discover, search: next ? { q: next } : {}, replace: true })
  }
  // Search once typing pauses.
  const searchLater = useEffectEvent(runSearch)
  useEffect(() => {
    const timer = window.setTimeout(() => searchLater(input), 400)
    return () => window.clearTimeout(timer)
  }, [input])

  const results = query ? search?.results ?? [] : []

  return (
    <div className="space-y-6">
      <PageHeader title="Discover" description="Browse and search movies and shows, see whether a media server already has them and request what’s missing." />

      <Tabs value={tab} onValueChange={(next) => setTab(next as typeof tab)} className="space-y-6">
        {feature.discover ? (
          <TabsList>
            <TabsTrigger value="discover">Discover</TabsTrigger>
            <TabsTrigger value="requests">My requests</TabsTrigger>
            <TabsTrigger value="issues">My issues</TabsTrigger>
          </TabsList>
        ) : null}
        <TabsContent value="discover" className="space-y-6">
          <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => runSearch(input)} autoFocus />

          {error ? (
            <Alert variant="destructive">
              <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
              <AlertTitle>Search failed</AlertTitle>
              <AlertDescription>{(error as Error).message}</AlertDescription>
            </Alert>
          ) : !query && trending.error ? (
            <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">Type a title to search.</div>
          ) : !query ? (
            <div className="space-y-6">
              {DISCOVER_LISTS.map((list) => <DiscoverRow key={list.id} list={list} />)}
            </div>
          ) : loading && !search ? (
            <div className={DISCOVER_GRID}>
              {Array.from({ length: 12 }).map((_, idx) => (
                <Skeleton key={idx} className="aspect-2/3 w-full rounded-lg" />
              ))}
            </div>
          ) : results.length === 0 ? (
            <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">Nothing found for “{query}”.</div>
          ) : (
            <div className="space-y-4">
              <div className={DISCOVER_GRID}>
                {results.map((title) => <DiscoverPoster key={`${title.media_type}-${title.tmdb_id}`} title={title} />)}
              </div>
              {search && search.total_pages > 1 ? (
                <div className="flex items-center justify-center gap-2">
                  <Button variant="outline" size="sm" onClick={() => setPage((p) => p - 1)} disabled={page <= 1 || loading}><FontAwesomeIcon icon={faChevronLeft} />Previous</Button>
                  <span className="text-sm text-muted-foreground">Page {page} of {search.total_pages}</span>
                  <Button variant="outline" size="sm" onClick={() => setPage((p) => p + 1)} disabled={page >= search.total_pages || loading}>Next<FontAwesomeIcon icon={faChevronRight} /></Button>
                </div>
              ) : null}
            </div>
          )}

          {(query && search?.source === 'tmdb') || (browsing && trending.titles) ? (
            <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
          ) : query && search?.source === 'arr' ? (
            <p className="border-t pt-4 text-xs text-muted-foreground">Results come from Radarr and Sonarr because TMDB isn’t available.</p>
          ) : null}
        </TabsContent>
        <TabsContent value="requests">{tab === 'requests' ? <MyRequests /> : null}</TabsContent>
        <TabsContent value="issues">{tab === 'issues' ? <IssueList filter={{ scope: 'mine' }} empty="You haven’t reported any problems. Open a title on a media server to report one." /> : null}</TabsContent>
      </Tabs>
    </div>
  )
}

export default DiscoverPage
