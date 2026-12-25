import { faCompactDisc, faUsers } from '@fortawesome/free-solid-svg-icons'
import { PosterCarousel } from '../library/LibraryOverview'
import { useAlbumArtists, useMoreAlbums } from '../../hooks/useDiscover'
import { artistRole } from '../../lib/music'
import { AlbumCover, DISCOVER_ROW_ITEM, PersonCard } from './DiscoverPosters'
import { Skeleton } from '@/components/ui/skeleton'

const ROW_ITEM = `${DISCOVER_ROW_ITEM} py-2`

/** Who made an album, like a movie's cast: its artist, then the members of a group. Shows nothing when nobody is known. */
export const AlbumArtists = ({ albumId }: { albumId: string }) => {
  const { artists, loading } = useAlbumArtists(albumId)
  if (!loading && !artists?.length) return null
  const several = (artists ?? []).filter((person) => !person.member).length > 1
  return (
    <PosterCarousel icon={faUsers} title={several ? 'Artists' : 'Artist'} label="artists">
      {artists ? artists.map((person) => <PersonCard key={person.id} personId={0} name={person.name} role={artistRole(person)} photo={person.photo_url} className={ROW_ITEM} />)
        : Array.from({ length: 4 }).map((_, i) => <div key={i} className={ROW_ITEM}><Skeleton className="aspect-2/3 w-full rounded-xl" /></div>)}
    </PosterCarousel>
  )
}

/** The artist's other albums, the most played first. */
export const MoreByArtist = ({ albumId }: { albumId: string }) => {
  const { more } = useMoreAlbums(albumId)
  if (!more?.artist || more.results.length === 0) return null
  return (
    <PosterCarousel icon={faCompactDisc} title={`More by ${more.artist}`} label="more albums">
      {more.results.map((album) => <AlbumCover key={album.id} album={album} className={ROW_ITEM} />)}
    </PosterCarousel>
  )
}
