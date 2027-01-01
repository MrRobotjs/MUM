import type { ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PagedPosterGrid } from './DiscoverPagedGrid'
import { AlbumCover } from './DiscoverPosters'
import { SearchProgress } from './DiscoverSearch'
import { useDiscoverMusic } from '../../hooks/useDiscover'
import { countMusicFilters, type MusicQuery } from '../../lib/music'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

export const MusicNotice = () => <p className="border-t pt-4 text-xs text-muted-foreground">Albums come from MusicBrainz and ListenBrainz, covers from the Cover Art Archive.</p>

/** Every album that matches or is found, loading on as the end comes near. */
export const AllAlbums = ({ query, empty }: { query: MusicQuery; empty: ReactNode }) => {
  const { albums, error, loading, loadingMore, hasMore, loadMore, retry, retries } = useDiscoverMusic(query)
  return (
    <>
      {query.q && loading ? <SearchProgress retries={retries} /> : null}
      {countMusicFilters(query) && !query.q && loading ? <p role="status" className="text-sm text-muted-foreground">{query.sort?.startsWith('release-') ? 'Looking through the new albums.' : 'Looking through the most played albums. A rare genre can take a while the first time.'}</p> : null}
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
        <PagedPosterGrid square posters={albums?.map((album) => <AlbumCover key={album.id} album={album} />)} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} empty={empty} />
      )}
    </>
  )
}
