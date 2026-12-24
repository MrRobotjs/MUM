import { useEffect, useEffectEvent, useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDownWideShort, faCircleExclamation, faMusic } from '@fortawesome/free-solid-svg-icons'
import { PagedPosterGrid } from '../components/discover/DiscoverPagedGrid'
import { AlbumCover } from '../components/discover/DiscoverPosters'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { useDiscoverMusic } from '../hooks/useDiscover'
import { searchText } from '../lib/discover'
import { MUSIC_SORTS, musicSearch, type MusicSort } from '../lib/music'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

/** Says that a search is still going on, and how often MusicBrainz was asked again. */
const SearchProgress = ({ retries }: { retries: number }) => (
  <div className="text-center">
    <p role="status" className="flex items-center justify-center gap-2 text-sm"><Spinner className="size-4" />{retries ? 'Still searching…' : 'Searching…'}</p>
    {/* The line is kept free, so nothing moves when the counter appears. */}
    <p className="mt-1 min-h-4 text-xs text-muted-foreground tabular-nums">{retries ? `Retry ${retries}` : null}</p>
  </div>
)

/** Albums in one grid, sorted as chosen or searched; both are kept in the address. */
export const DiscoverMusicPage = () => {
  const query = musicSearch(useSearch({ strict: false }) as Record<string, unknown>)
  const navigate = useNavigate()
  const [input, setInput] = useState(query.q ?? '')
  const [seen, setSeen] = useState(query.q)
  // Back and Forward change the search in the address; the box follows.
  if (seen !== query.q) {
    setSeen(query.q)
    if ((searchText(input) ?? undefined) !== query.q) setInput(query.q ?? '')
  }
  const { albums, error, loading, loadingMore, hasMore, loadMore, retry, retries } = useDiscoverMusic(query)

  const runSearch = (text: string) => {
    const q = searchText(text) ?? undefined
    if (q !== query.q) void navigate({ to: appPaths.discoverMusic, search: musicSearch({ ...query, q }), replace: true })
  }
  // Search once typing pauses.
  const searchLater = useEffectEvent(runSearch)
  useEffect(() => {
    const timer = window.setTimeout(() => searchLater(input), 600)
    return () => window.clearTimeout(timer)
  }, [input])

  return (
    <div className="space-y-6">
      <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => runSearch(input)} label="Search albums and artists" />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="flex min-w-0 items-center gap-3 text-2xl font-bold sm:text-3xl">
          <FontAwesomeIcon icon={faMusic} className="size-5 text-muted-foreground" />Music
        </h1>
        {/* A search lists its most played albums first; the sorts are for browsing. */}
        {query.q ? null : (
          <div className="flex flex-wrap items-center gap-2">
            <FontAwesomeIcon icon={faArrowDownWideShort} className="text-muted-foreground" aria-hidden="true" />
            <Select value={query.sort ?? 'popular-week'} onValueChange={(sort) => void navigate({ to: appPaths.discoverMusic, search: musicSearch({ sort: sort as MusicSort }) })}>
              <SelectTrigger className="w-60" aria-label="Sort by"><SelectValue /></SelectTrigger>
              <SelectContent>
                {MUSIC_SORTS.map((s) => <SelectItem key={s.id} value={s.id}>{s.label}</SelectItem>)}
              </SelectContent>
            </Select>
          </div>
        )}
      </div>
      {query.q && loading ? <SearchProgress retries={retries} /> : null}
      {error && !loading && !albums?.length ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Music can’t be shown</AlertTitle>
          <AlertDescription>
            {(error as Error).message}
            <Button variant="outline" size="sm" className="mt-2" onClick={retry}>Try again</Button>
          </AlertDescription>
        </Alert>
      ) : (
        <PagedPosterGrid square posters={albums?.map((album) => <AlbumCover key={album.id} album={album} />)} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry}
          empty={query.q ? `Nothing found for “${query.q}”.` : 'ListenBrainz lists no albums right now.'} />
      )}
      <p className="border-t pt-4 text-xs text-muted-foreground">Albums come from MusicBrainz and ListenBrainz, covers from the Cover Art Archive.</p>
    </div>
  )
}

export default DiscoverMusicPage
