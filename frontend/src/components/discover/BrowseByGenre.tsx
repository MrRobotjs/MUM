import { Link } from '@tanstack/react-router'
import { GENRE_CARD, GenrePicture } from './GenrePicture'
import { DiscoverRow } from './DiscoverRow'
import { useDiscoverGenres, useGenrePictures, useMusicGenrePictures } from '../../hooks/useDiscover'
import { withAnime, type DiscoverMediaType } from '../../lib/discover'
import { GENRES_WITH_PAGE, genreName } from '../../lib/music'
import { appLinks } from '../../router/appLinks'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const CARD = 'w-44 flex-none snap-start md:w-60'
const LINKED_CARD = cn(GENRE_CARD, 'ring-transparent', CARD)

/** Every genre of movies or TV shows as a picture card that opens the genre's page; hidden when TMDB can't list them. */
export const BrowseByGenre = ({ type }: { type: DiscoverMediaType }) => {
  const { data: genres, error } = useDiscoverGenres(type)
  const pictures = useGenrePictures(type)
  if (error || genres?.length === 0) return null
  return (
    <DiscoverRow title="Browse by genre">
      {genres
        ? withAnime(genres).map(({ id, name }, i) => <Link key={id} {...appLinks.discoverGenre(type, id)} className={LINKED_CARD}><GenrePicture name={name} place={i} picture={pictures?.get(id)} /></Link>)
        : Array.from({ length: 8 }, (_, i) => <Skeleton key={i} className={cn(CARD, 'aspect-video rounded-lg')} />)}
    </DiscoverRow>
  )
}

/** The music genres with a page, as the same cards. */
export const BrowseMusicByGenre = () => {
  const pictures = useMusicGenrePictures()
  return (
    <DiscoverRow title="Browse by genre">
      {GENRES_WITH_PAGE.map((genre, i) => <Link key={genre} {...appLinks.discoverMusicGenre(genre)} className={LINKED_CARD}><GenrePicture name={genreName(genre)} place={i} picture={pictures?.get(genre)} /></Link>)}
    </DiscoverRow>
  )
}
