import { Link } from '@tanstack/react-router'
import { GENRE_CARD, GenrePicture } from './GenrePicture'
import { DiscoverRow } from './DiscoverRow'
import { useDiscoverGenres, useGenrePictures } from '../../hooks/useDiscover'
import { withAnime, type DiscoverMediaType } from '../../lib/discover'
import { appLinks } from '../../router/appLinks'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const CARD = 'w-44 flex-none snap-start md:w-60'

/** Every genre of movies or TV shows as a picture card that opens the genre's page; hidden when TMDB can't list them. */
export const BrowseByGenre = ({ type }: { type: DiscoverMediaType }) => {
  const { data: genres, error } = useDiscoverGenres(type)
  const pictures = useGenrePictures(type)
  if (error || genres?.length === 0) return null
  return (
    <DiscoverRow title="Browse by genre">
      {genres
        ? withAnime(genres).map(({ id, name }, i) => <Link key={id} {...appLinks.discoverGenre(type, id)} className={cn(GENRE_CARD, 'ring-transparent', CARD)}><GenrePicture name={name} place={i} picture={pictures?.get(id)} /></Link>)
        : Array.from({ length: 8 }, (_, i) => <Skeleton key={i} className={cn(CARD, 'aspect-video rounded-lg')} />)}
    </DiscoverRow>
  )
}
