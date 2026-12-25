import type { ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faFilm, faMusic, faTableCellsLarge, faTv } from '@fortawesome/free-solid-svg-icons'
import { PagedPosterGrid } from './DiscoverPagedGrid'
import { AlbumCover, AlbumLoadingCard, DiscoverPoster } from './DiscoverPosters'
import { SearchProgress } from './DiscoverSearch'
import { useDiscoverMusic, useDiscoverSearchPages } from '../../hooks/useDiscover'
import { albumsNeeded, isSearchType, mixResults, type DiscoverSearchType } from '../../lib/discoverSearch'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

const TABS = [
  { id: 'all', label: 'All', icon: faTableCellsLarge },
  { id: 'movie', label: 'Movies', icon: faFilm },
  { id: 'tv', label: 'TV Shows', icon: faTv },
  { id: 'album', label: 'Music', icon: faMusic },
] as const

// TMDB answers with this many titles a page.
const TITLES_PER_PAGE = 20

/** One kind of result is missing from the mix, while the rest still shows. */
const MissingResults = ({ children, retry }: { children: ReactNode; retry: () => void }) => (
  <div className="flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted-foreground">
    <span className="flex items-center gap-2"><FontAwesomeIcon icon={faCircleExclamation} />{children}</span>
    <Button variant="outline" size="sm" onClick={retry}>Try again</Button>
  </div>
)

/**
 * What a Discover search found: everything mixed, or one kind on its own tab.
 * Music has its own query because it is asked for only after a longer pause
 * in typing; until the two agree, the albums count as loading.
 */
export const DiscoverSearchResults = ({ query, musicQuery, type, onType }: { query: string; musicQuery: string | null; type?: DiscoverSearchType; onType: (type?: DiscoverSearchType) => void }) => {
  const wantsTitles = type !== 'album'
  const wantsMusic = type === undefined || type === 'album'
  const titles = useDiscoverSearchPages(wantsTitles ? query : null, wantsTitles ? type : undefined)
  const music = useDiscoverMusic(wantsMusic && musicQuery === query ? { q: query } : null)

  const musicLoading = wantsMusic && (musicQuery !== query || music.loading)
  const foundTitles = titles.titles ?? []
  const albums = musicLoading ? [] : music.albums ?? []
  const moreAlbums = music.hasMore && !music.error
  const titlesFailed = Boolean(titles.error) && !titles.loading && !titles.titles
  const musicFailed = Boolean(music.error) && !musicLoading

  const posters = type === 'album'
    ? albums.map((album) => <AlbumCover key={album.id} album={album} />)
    : mixResults({ titles: foundTitles, albums, moreTitles: titles.hasMore, albumsToCome: musicLoading || moreAlbums }).map((result, i) =>
      result.kind === 'title' ? <DiscoverPoster key={`${result.title.media_type}-${result.title.tmdb_id}`} title={result.title} />
        : result.kind === 'album' ? <AlbumCover key={result.album.id} album={result.album} captioned />
          : <AlbumLoadingCard key={`waiting-${i}`} />)
  // Without a movie or show to go between, albums on their way fill the screen like any search.
  const waitingForMusic = musicLoading && foundTitles.length === 0 && !titles.loading
  const loading = titles.loading || waitingForMusic
  const error = titlesFailed ? titles.error : music.error

  const loadMore = () => {
    if (titles.hasMore) titles.loadMore()
    const short = !titles.hasMore || albums.length < albumsNeeded(foundTitles.length + TITLES_PER_PAGE)
    if (moreAlbums && !music.loadingMore && short) music.loadMore()
  }

  return (
    <Tabs value={type ?? 'all'} onValueChange={(tab) => onType(isSearchType(tab) ? tab : undefined)} className="gap-6">
      {/* A phone has room for one name: the open tab's. */}
      <TabsList aria-label="What to search" className="h-11 w-full gap-0.5 md:h-9 md:w-fit">
        {TABS.map((tab) => (
          <TabsTrigger key={tab.id} value={tab.id} aria-label={tab.label} className="gap-2 data-[state=active]:flex-2 md:flex-none md:px-3 md:data-[state=active]:flex-none">
            <FontAwesomeIcon icon={tab.icon} />
            <span className={cn(tab.id !== (type ?? 'all') && 'hidden md:inline')}>{tab.label}</span>
          </TabsTrigger>
        ))}
      </TabsList>
      <TabsContent value={type ?? 'all'} className="space-y-6">
        {waitingForMusic ? <SearchProgress retries={music.retries} /> : null}
        {!loading && posters.length === 0 && error ? (
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertTitle>Search failed</AlertTitle>
            <AlertDescription>
              {(error as Error).message}
              <Button variant="outline" size="sm" className="mt-2" onClick={titlesFailed ? titles.retry : music.retry}>Try again</Button>
            </AlertDescription>
          </Alert>
        ) : !loading && posters.length === 0 ? (
          <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{`Nothing found for “${query}”.`}</div>
        ) : (
          <>
            {titlesFailed && !loading ? <MissingResults retry={titles.retry}>Movies and shows can’t be searched right now.</MissingResults> : null}
            {type === undefined && musicFailed && !loading ? <MissingResults retry={music.retry}>Music can’t be searched right now.</MissingResults> : null}
            <PagedPosterGrid square={type === 'album'} posters={posters} loading={loading}
              loadingMore={titles.hasMore ? titles.loadingMore : music.loadingMore} hasMore={titles.hasMore || (type === 'album' ? music.hasMore : moreAlbums)} loadMore={loadMore}
              error={type === 'album' ? music.error : titles.titles ? titles.error : undefined} retry={type === 'album' ? music.retry : titles.retry} empty={null} />
          </>
        )}
        {titles.source || albums.length > 0 ? (
          <div className="space-y-1 border-t pt-4 text-xs text-muted-foreground">
            {titles.source === 'tmdb' ? <p>This product uses the TMDB API but is not endorsed or certified by TMDB.</p> : null}
            {titles.source === 'arr' ? <p>Movies and shows come from your Arr apps because TMDB isn’t available.</p> : null}
            {albums.length > 0 ? <p>Albums come from MusicBrainz, covers from the Cover Art Archive.</p> : null}
          </div>
        ) : null}
      </TabsContent>
    </Tabs>
  )
}
