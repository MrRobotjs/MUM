import type { DiscoverTitle } from './discover'
import { musicSearch, type DiscoverAlbum } from './music'

/** What a Discover search can be narrowed to; without one it covers everything. */
export type DiscoverSearchType = 'movie' | 'tv' | 'album'

export const isSearchType = (v: unknown): v is DiscoverSearchType => v === 'movie' || v === 'tv' || v === 'album'

/** Reads the address's search, keeping only valid values. */
export const discoverSearchAddress = (search: Record<string, unknown>): { q?: string; type?: DiscoverSearchType } => {
  const { q } = musicSearch({ q: search.q })
  return q ? { q, ...(isSearchType(search.type) ? { type: search.type } : {}) } : {}
}

/** How many albums sit among this many movies and shows: one for every two. */
export const albumsNeeded = (titles: number) => Math.ceil(titles / 2)

export type MixedResult = { kind: 'title'; title: DiscoverTitle } | { kind: 'album'; album: DiscoverAlbum } | { kind: 'waiting' }

/**
 * One list of movies, shows and albums: a title, an album, a title, and so
 * on, each kind in its own order of best matches. Albums still to come keep
 * their places, so nothing moves when they arrive. With none left to come
 * the titles close up, and albums left over follow the last title.
 */
export function mixResults({ titles, albums, moreTitles, albumsToCome }: { titles: DiscoverTitle[]; albums: DiscoverAlbum[]; moreTitles: boolean; albumsToCome: boolean }): MixedResult[] {
  const mixed: MixedResult[] = []
  let next = 0
  titles.forEach((title, i) => {
    mixed.push({ kind: 'title', title })
    if (i % 2 !== 0) return
    const album = albums[next++]
    if (album) mixed.push({ kind: 'album', album })
    else if (albumsToCome) mixed.push({ kind: 'waiting' })
  })
  if (!moreTitles) mixed.push(...albums.slice(next).map((album) => ({ kind: 'album' as const, album })))
  return mixed
}
