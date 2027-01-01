import { DISCOVER_ROW_ITEM, DiscoverRowItem } from './DiscoverPosters'
import { DiscoverRow } from './DiscoverRow'
import { useDiscoverBrowse } from '../../hooks/useDiscover'
import { bestNewReleases, genreRowNote, type DiscoverMediaType } from '../../lib/discover'
import { appPaths } from '../../router/appLinks'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const SHOWN = 20

/** Well rated movies or TV shows of the last year, most popular first; left out when there are none. */
export const BestNewReleases = ({ type }: { type: DiscoverMediaType }) => {
  const query = bestNewReleases(type)
  const { titles, error, loading } = useDiscoverBrowse(type, query)
  if (!loading && (error || !titles?.length)) return null
  return (
    <DiscoverRow title="Best new releases" description={genreRowNote(type, 'best-new')} all={{ to: type === 'movie' ? appPaths.discoverMovies : appPaths.discoverTvShows, search: query }}>
      {titles ? titles.slice(0, SHOWN).map((title) => <DiscoverRowItem key={title.tmdb_id} title={title} />)
        : Array.from({ length: 10 }, (_, i) => <Skeleton key={i} className={cn(DISCOVER_ROW_ITEM, 'aspect-2/3 rounded-lg')} />)}
    </DiscoverRow>
  )
}
