import { useEffect, useEffectEvent, useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faMusic } from '@fortawesome/free-solid-svg-icons'
import { PagedPosterGrid } from '../components/discover/DiscoverPagedGrid'
import { AlbumCover } from '../components/discover/DiscoverPosters'
import { DiscoverSearchField, SearchProgress } from '../components/discover/DiscoverSearch'
import { FilterButton } from '../components/discover/FilterButton'
import { MusicFilters } from '../components/discover/MusicFilters'
import { useDiscoverMusic } from '../hooks/useDiscover'
import { searchText } from '../lib/discover'
import { countMusicFilters, musicSearch, type MusicQuery } from '../lib/music'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

/** Albums in one grid, sorted as chosen or searched and narrowed by type and genre; all of it is kept in the address. */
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

  const [filtering, setFiltering] = useState(false)
  // The dialog is mounted the first time it is opened, and anew each time, so it starts from what the page shows.
  const [opened, setOpened] = useState(0)
  const active = countMusicFilters(query)

  const show = (next: MusicQuery, replace = false) => void navigate({ to: appPaths.discoverMusic, search: musicSearch(next), replace })
  const showFiltered = (next: MusicQuery) => {
    setFiltering(false)
    if (JSON.stringify(musicSearch(next)) !== JSON.stringify(query)) show(next)
  }
  const runSearch = (text: string) => {
    const q = searchText(text) ?? undefined
    if (q !== query.q) show({ ...query, q }, true)
  }
  // Search once typing pauses.
  const searchLater = useEffectEvent(runSearch)
  useEffect(() => {
    const timer = window.setTimeout(() => searchLater(input), 600)
    return () => window.clearTimeout(timer)
  }, [input])

  return (
    <div className="space-y-6">
      <div className="flex gap-2">
        <div className="min-w-0 flex-1"><DiscoverSearchField value={input} onChange={setInput} onSubmit={() => runSearch(input)} label="Search albums and artists" /></div>
        <FilterButton active={active} onClick={() => { setOpened(opened + 1); setFiltering(true) }} />
      </div>
      <h1 className="flex min-w-0 items-center gap-3 text-2xl font-bold sm:text-3xl">
        <FontAwesomeIcon icon={faMusic} className="size-5 text-muted-foreground" />Music
      </h1>
      {opened ? <MusicFilters key={opened} query={query} open={filtering} onOpenChange={setFiltering} onApply={showFiltered} /> : null}
      {query.genres && !query.q && query.sort?.startsWith('release-') ? <p className="text-sm text-muted-foreground">Most new albums have no genre yet, so only a few can be found by one.</p> : null}
      {query.q && loading ? <SearchProgress retries={retries} /> : null}
      {active && !query.q && loading ? <p role="status" className="text-sm text-muted-foreground">{query.sort?.startsWith('release-') ? 'Looking through the new albums.' : 'Looking through the most played albums. A rare genre can take a while the first time.'}</p> : null}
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
          empty={active ? 'No albums match these filters.' : query.q ? `Nothing found for “${query.q}”.` : 'ListenBrainz lists no albums right now.'} />
      )}
      <p className="border-t pt-4 text-xs text-muted-foreground">Albums come from MusicBrainz and ListenBrainz, covers from the Cover Art Archive.</p>
    </div>
  )
}

export default DiscoverMusicPage
