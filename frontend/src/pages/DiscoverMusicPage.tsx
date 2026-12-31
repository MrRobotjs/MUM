import { useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components/common/PageHeader'
import { PagedPosterGrid } from '../components/discover/DiscoverPagedGrid'
import { AlbumCover } from '../components/discover/DiscoverPosters'
import { DiscoverSearchField, SearchProgress } from '../components/discover/DiscoverSearch'
import { FilterButton } from '../components/discover/FilterButton'
import { MusicFilters } from '../components/discover/MusicFilters'
import { useDiscoverMusic } from '../hooks/useDiscover'
import { useDiscoverSearchInput } from '../hooks/useDiscoverSearchInput'
import { countMusicFilters, musicSearch, type MusicQuery } from '../lib/music'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

/** Albums in one grid, sorted as chosen or searched and narrowed by type and genre; all of it is kept in the address. */
export const DiscoverMusicPage = () => {
  const query = musicSearch(useSearch({ strict: false }) as Record<string, unknown>)
  const navigate = useNavigate()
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
  const input = useDiscoverSearchInput(query.q, (q) => show({ ...query, q }, true), 600)

  return (
    <div className="space-y-6">
      {/* On a phone the results start at the top of the screen. */}
      <div className={query.q ? 'hidden md:block' : undefined}>
        <PageHeader title="Music" description="Browse and search albums, see whether a media server already has them and request what’s missing." />
      </div>
      <div className="flex gap-2">
        <div className="min-w-0 flex-1"><DiscoverSearchField {...input} label="Search albums and artists" /></div>
        <FilterButton active={active} onClick={() => { setOpened(opened + 1); setFiltering(true) }} />
      </div>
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
