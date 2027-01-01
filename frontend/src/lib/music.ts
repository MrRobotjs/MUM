import { ApiError, requestJson } from '../util/apiClient'
import { addressSearch, isDiscoverImage, parseAvailability, parseRequestState, type DiscoverAvailability, type DiscoverRequestState } from './discover'
import type { DateSpan } from './releaseDates'

/** An album on the Music page, by its MusicBrainz release group ID. */
export type DiscoverAlbum = {
  id: string
  title: string
  artist: string
  /** Album, EP or Single; empty when unknown. */
  type: string
  year: number | null
  cover_url: string | null
  availability: DiscoverAvailability[]
  /** The open request for it. */
  request: DiscoverRequestState | null
  /** On the request blocklist; only administrators see blocked albums. */
  blocked: boolean
}

/** The artist is set only when it isn't the album's. */
export type AlbumTrack = { disc: number; position: number; title: string; duration_ms: number | null; artist: string }

export type DiscoverAlbumDetails = DiscoverAlbum & {
  /** What sort of album it is besides its type: Live, Compilation, …; often unknown, and so empty. */
  kinds: string[]
  /** Null when only the year or month is known. */
  release_date: string | null
  genres: string[]
  label: string
  /** Why an administrator blocked it, if they said. */
  blocked_reason: string | null
  tracks: AlbumTrack[]
}

/** Someone who made an album: an artist it's credited to, or a member of one. */
export type AlbumArtist = {
  id: string
  name: string
  member: boolean
  /** Group, Person, Orchestra, …; empty when unknown. */
  type: string
  /** What a member plays, singing included; often unknown, and so empty. */
  instruments: string[]
  /** No longer in the group. */
  former: boolean
  photo_url: string | null
}

/** Who made an album; not complete while MusicBrainz is too busy to name a group's members. */
export type AlbumArtists = { artists: AlbumArtist[]; complete: boolean }

/** An artist's other albums; no artist for an album by many. */
export type MoreAlbums = { artist: string | null; results: DiscoverAlbum[] }

export type DiscoverAlbums = { page: number; total_pages: number; results: DiscoverAlbum[] }

/** How the Music page can be sorted; the popular ones are ListenBrainz's most played albums. */
export const MUSIC_SORTS = [
  { id: 'popular-week', label: 'Popular This Week' },
  { id: 'popular-month', label: 'Popular This Month' },
  { id: 'popular-year', label: 'Popular This Year' },
  { id: 'popular-all', label: 'Popular All Time' },
  { id: 'release-desc', label: 'Release Date Descending' },
  { id: 'release-asc', label: 'Release Date Ascending' },
] as const
export type MusicSort = typeof MUSIC_SORTS[number]['id']

/** The types the Music page can be narrowed to. */
export const ALBUM_TYPES = [{ id: 'album', name: 'Album' }, { id: 'ep', name: 'EP' }] as const
export type AlbumType = typeof ALBUM_TYPES[number]['id']

/** The genres offered without searching, named as MusicBrainz does. */
export const COMMON_GENRES: readonly string[] = ['pop', 'rock', 'hip hop', 'r&b', 'electronic', 'k-pop', 'indie', 'metal', 'jazz', 'soul', 'country', 'folk', 'classical', 'punk', 'reggae', 'latin']
export const MUSIC_GENRES_MAX = 10
/** The common genres with a page of their own; the charts have only a handful of reggae and latin albums. */
export const GENRES_WITH_PAGE: readonly string[] = COMMON_GENRES.filter((genre) => genre !== 'reggae' && genre !== 'latin')

/** A genre as it's shown: "Trip hop", "R&B". */
export const genreName = (genre: string) => (genre === 'r&b' ? 'R&B' : genre.charAt(0).toUpperCase() + genre.slice(1))

/** The name of a genre's page: "Hip Hop Albums". */
export const musicGenreTitle = (genre: string) => `${genre.split(' ').map(genreName).join(' ')} Albums`

/** What the Music page keeps in its address: a sort, a search and the filters, which narrow both. The years are "1990-1999", or one end of it. */
export type MusicQuery = { sort?: MusicSort; q?: string; types?: AlbumType[]; genres?: string[]; exclude_genres?: string[]; years?: string }

const isMusicSort = (v: unknown): v is MusicSort => MUSIC_SORTS.some((s) => s.id === v)
const isAlbumType = (v: unknown): v is AlbumType => ALBUM_TYPES.some((t) => t.id === v)
// A comma separates the genres when they're asked for.
const isGenre = (v: unknown): v is string => typeof v === 'string' && v.length <= 60 && v === v.trim().toLowerCase() && v !== '' && !v.includes(',')
const isYears = (v: unknown): v is string => {
  const [, from, to] = (typeof v === 'string' && /^(\d{4})?-(\d{4})?$/.exec(v)) || []
  return Boolean(from || to) && (from ?? '1870') >= '1870' && (to ?? '2200') <= '2200' && (from ?? '1870') <= (to ?? '2200')
}
const listOf = (v: unknown): unknown[] => (Array.isArray(v) ? [...new Set(v)] : [])

/** The years as the days they cover, and back. */
export const yearsSpan = (years: string | undefined): DateSpan => {
  const [from, to] = (years ?? '').split('-')
  return { ...(from ? { from: `${from}-01-01` } : {}), ...(to ? { to: `${to}-12-31` } : {}) }
}
export const spanYears = ({ from, to }: DateSpan) => (from || to ? `${from?.slice(0, 4) ?? ''}-${to?.slice(0, 4) ?? ''}` : undefined)

/** How many types are picked, and genres shown or hidden; the years count once. */
export const countMusicFilters = (query: MusicQuery) => (query.types?.length ?? 0) + (query.genres?.length ?? 0) + (query.exclude_genres?.length ?? 0) + (query.years ? 1 : 0)

/** Genres with the typed text, the ones that start with it first, without those already picked. */
export const findGenres = (genres: string[], typed: string, picked: string[]) => {
  const words = typed.trim().toLowerCase()
  if (!words) return []
  const found = genres.filter((genre) => genre.includes(words) && !picked.includes(genre))
  return [...found.filter((genre) => genre.startsWith(words)), ...found.filter((genre) => !genre.startsWith(words))].slice(0, 50)
}

/** Reads the address's query, keeping only valid values. */
export const musicSearch = (search: Record<string, unknown>): MusicQuery => {
  const q = addressSearch(search.q)
  const types = listOf(search.types).filter(isAlbumType)
  const genres = listOf(search.genres).filter(isGenre).slice(0, MUSIC_GENRES_MAX)
  const hidden = listOf(search.exclude_genres).filter(isGenre).filter((genre) => !genres.includes(genre)).slice(0, MUSIC_GENRES_MAX)
  return { ...(isMusicSort(search.sort) && search.sort !== 'popular-week' ? { sort: search.sort } : {}), ...(q ? { q } : {}), ...(types.length ? { types } : {}), ...(genres.length ? { genres } : {}), ...(hidden.length ? { exclude_genres: hidden } : {}), ...(isYears(search.years) ? { years: search.years } : {}) }
}

export const albumId = (v: unknown): v is string => typeof v === 'string' && /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(v)

export const discoverMusicPath = (query: MusicQuery, page: number) =>
  `/api/discover/music?${new URLSearchParams({ ...(query.q ? { query: query.q } : { sort: query.sort ?? 'popular-week' }),
    ...(query.types?.length ? { types: query.types.join(',') } : {}), ...(query.genres?.length ? { genres: query.genres.join(',') } : {}),
    ...(query.exclude_genres?.length ? { exclude_genres: query.exclude_genres.join(',') } : {}), ...(query.years ? { years: query.years } : {}), page: String(page) })}`

export const discoverAlbumPath = (id: string) => `/api/discover/music/${id}`
export const albumArtistsPath = (id: string) => `${discoverAlbumPath(id)}/artists`
export const moreAlbumsPath = (id: string) => `${discoverAlbumPath(id)}/more`
export const MUSIC_GENRES_PATH = '/api/discover/music/genres'
export const MUSIC_GENRE_PICTURES_PATH = `${MUSIC_GENRES_PATH}/pictures?${new URLSearchParams({ genres: COMMON_GENRES.join(',') })}`

/** A row on a music genre's page; `browse` lists everything in it on Music. */
export type MusicGenreRow = { id: string; title: string; browse: MusicQuery; results: DiscoverAlbum[] }
/** A genre's rows; not complete while the charts are still being read. */
export type MusicGenreRows = { rows: MusicGenreRow[]; complete: boolean }

/** A genre as it is in an address, or nothing when it can't be one. */
export const readMusicGenre = (v: unknown) => (isGenre(v) ? v : null)
export const musicGenreRowsPath = (genre: string) => `${MUSIC_GENRES_PATH}/${encodeURIComponent(genre)}/rows`

/** What a row's name leaves open; the decades speak for themselves. */
export const musicRowNote = (row: string) =>
  ({ 'popular-week': 'The most played this week', new: 'Out since last year and played the most this year', 'all-time': 'The most played of all time' } as Record<string, string>)[row]

const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length <= max
const texts = (v: unknown, count: number): v is string[] => Array.isArray(v) && v.length <= count && v.every((s) => text(s, 200) && s !== '')
const whole = (v: unknown, min: number, max: number) => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max

function parseAlbum(value: unknown): DiscoverAlbum {
  const v = value as DiscoverAlbum
  if (!v || !albumId(v.id) || !text(v.title, 600) || v.title === '' || !text(v.artist, 600) || !text(v.type, 40) || !(v.year === null || whole(v.year, 1870, 2200)) ||
    !(v.cover_url === null || isDiscoverImage(v.cover_url)) || !Array.isArray(v.availability) || v.availability.length > 100 || typeof v.blocked !== 'boolean')
    throw Error('Invalid album')
  return { id: v.id, title: v.title, artist: v.artist, type: v.type, year: v.year, cover_url: v.cover_url, availability: v.availability.map(parseAvailability), request: parseRequestState(v.request), blocked: v.blocked }
}

function parseTrack(value: unknown): AlbumTrack {
  const v = value as AlbumTrack
  if (!v || !whole(v.disc, 1, 1000) || !whole(v.position, 1, 10000) || !text(v.title, 600) || v.title === '' || !(v.duration_ms === null || whole(v.duration_ms, 1, 86400000)) || !text(v.artist, 600))
    throw Error('Invalid track')
  return { disc: v.disc, position: v.position, title: v.title, duration_ms: v.duration_ms, artist: v.artist }
}

export function parseDiscoverAlbums(value: unknown): DiscoverAlbums {
  const v = value as DiscoverAlbums
  if (!v || !whole(v.page, 1, 500) || !whole(v.total_pages, 1, 501) || !Array.isArray(v.results) || v.results.length > 40) throw Error('Invalid albums')
  return { page: v.page, total_pages: v.total_pages, results: v.results.map(parseAlbum) }
}

export function parseDiscoverAlbum(value: unknown): DiscoverAlbumDetails {
  const album = parseAlbum(value)
  const v = value as DiscoverAlbumDetails
  if (!texts(v.kinds, 10) || !(v.release_date === null || (typeof v.release_date === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v.release_date))) || !texts(v.genres, 10) || !text(v.label, 400) ||
    (v.blocked_reason !== null && (!album.blocked || !text(v.blocked_reason, 200) || v.blocked_reason === '')) ||
    !Array.isArray(v.tracks) || v.tracks.length > 500)
    throw Error('Invalid album')
  return { ...album, kinds: [...v.kinds], release_date: v.release_date, genres: [...v.genres], label: v.label, blocked_reason: v.blocked_reason, tracks: v.tracks.map(parseTrack) }
}

function parseAlbumArtist(value: unknown): AlbumArtist {
  const v = value as AlbumArtist
  if (!v || !albumId(v.id) || !text(v.name, 600) || v.name === '' || typeof v.member !== 'boolean' || !text(v.type, 40) || !texts(v.instruments, 10) || typeof v.former !== 'boolean' ||
    !(v.photo_url === null || isDiscoverImage(v.photo_url)))
    throw Error('Invalid artist')
  return { id: v.id, name: v.name, member: v.member, type: v.type, instruments: [...v.instruments], former: v.former, photo_url: v.photo_url }
}

export async function fetchAlbumArtists(path: string): Promise<AlbumArtists> {
  const { data } = await requestJson<{ data: { artists?: unknown; complete?: unknown } }>(path)
  if (!Array.isArray(data?.artists) || data.artists.length > 40 || typeof data.complete !== 'boolean') throw Error('Invalid artists')
  return { artists: data.artists.map(parseAlbumArtist), complete: data.complete }
}

export async function fetchMoreAlbums(path: string): Promise<MoreAlbums> {
  const { data } = await requestJson<{ data: MoreAlbums }>(path)
  if (!data || !(data.artist === null || text(data.artist, 600)) || !Array.isArray(data.results) || data.results.length > 40) throw Error('Invalid albums')
  return { artist: data.artist, results: data.results.map(parseAlbum) }
}

/** A genre's rows; their queries are read like an address, so only filters Music has come through. */
export function parseMusicGenreRows(value: unknown): MusicGenreRows {
  const v = value as { rows?: unknown; complete?: unknown } | null
  const rows = v?.rows
  if (!Array.isArray(rows) || rows.length > 30 || typeof v?.complete !== 'boolean' ||
    !rows.every((r) => r && text(r.id, 60) && text(r.title, 120) && r.browse && text(r.browse.genres, 60) && Array.isArray(r.results) && r.results.length <= 40)) throw Error('Invalid genre')
  return { rows: rows.map((r) => ({ id: r.id, title: r.title, browse: musicSearch({ ...r.browse, genres: [r.browse.genres] }), results: r.results.map(parseAlbum) })), complete: v.complete }
}

export const fetchMusicGenreRows = async (path: string) => parseMusicGenreRows((await requestJson<{ data: unknown }>(path)).data)

/** A cover for each common genre that has one, by the genre's name. */
export async function fetchMusicGenrePictures(path: string): Promise<Map<string, string>> {
  const { data } = await requestJson<{ data: { pictures?: unknown } }>(path)
  const v = data?.pictures
  if (!Array.isArray(v) || v.length > 100 || !v.every((p) => p && isGenre(p.genre) && (p.image_url === null || isDiscoverImage(p.image_url)))) throw Error('Invalid genre pictures')
  return new Map(v.flatMap((p) => (p.image_url ? [[p.genre, p.image_url]] : [])))
}

export async function fetchMusicGenres(path: string): Promise<string[]> {
  const { data } = await requestJson<{ data: { genres?: unknown } }>(path)
  if (!Array.isArray(data?.genres) || data.genres.length > 10000) throw Error('Invalid genres')
  return data.genres.filter(isGenre)
}

/** What an artist's card says under the name: "Group", "Drums, keyboards", "Former member". */
export const artistRole = (artist: Pick<AlbumArtist, 'member' | 'type' | 'instruments' | 'former'>) => {
  if (!artist.member) return artist.type === '' || artist.type === 'Person' ? 'Artist' : artist.type
  const plays = artist.instruments.join(', ')
  const part = plays && plays.charAt(0).toUpperCase() + plays.slice(1)
  return artist.former ? [part, 'Former member'].filter(Boolean).join(' · ') : part || 'Member'
}

export async function fetchDiscoverAlbums(path: string): Promise<DiscoverAlbums> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDiscoverAlbums(data)
}

// MusicBrainz is often too busy to search and usually answers a second later,
// so a search is repeated for a while before it counts as failed. A filter that
// takes long to fill a page answers the same, and goes on where it was.
const SEARCH_RETRIES = 15
const SEARCH_RETRY_FOR_MS = 30_000
// Short, because MUM itself keeps its requests to MusicBrainz a second apart.
const SEARCH_RETRY_PAUSE_MS = 250

const isMusicBusy = (error: unknown) =>
  error instanceof ApiError && error.status === 503 && (error.payload as { error?: { code?: string } } | undefined)?.error?.code === 'MUSIC_BUSY'

/** Searches or filters until there is an answer, telling onRetry which retry is next. It gives up once the search is no longer wanted. */
export async function searchAlbums(path: string, onRetry: (retry: number) => void, wanted: () => boolean, pause = SEARCH_RETRY_PAUSE_MS): Promise<DiscoverAlbums> {
  const started = Date.now()
  for (let retry = 1; ; retry++) {
    try {
      return await fetchDiscoverAlbums(path)
    } catch (error) {
      if (!isMusicBusy(error) || retry > SEARCH_RETRIES || Date.now() - started > SEARCH_RETRY_FOR_MS || !wanted()) throw error
      onRetry(retry)
      await new Promise((resolve) => setTimeout(resolve, pause))
      if (!wanted()) throw error
    }
  }
}

export async function fetchDiscoverAlbum(path: string): Promise<DiscoverAlbumDetails> {
  const { data } = await requestJson<{ data: { album?: unknown } }>(path)
  return parseDiscoverAlbum(data?.album)
}

/** "3:07", or "1:02:07" from an hour up. */
export const trackLength = (ms: number) => {
  const seconds = Math.round(ms / 1000)
  const [h, m, s] = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, String(seconds % 60).padStart(2, '0')]
  return h ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`
}

/** "17 tracks · 1 hr 1 min"; the time is left out unless every track's is known. */
export const describeTracks = (tracks: AlbumTrack[]) => {
  if (tracks.length === 0) return null
  const count = `${tracks.length} ${tracks.length === 1 ? 'track' : 'tracks'}`
  if (tracks.some((t) => t.duration_ms === null)) return count
  const minutes = Math.max(1, Math.round(tracks.reduce((sum, t) => sum + (t.duration_ms ?? 0), 0) / 60000))
  return `${count} · ${[minutes >= 60 ? `${Math.floor(minutes / 60)} hr` : '', minutes % 60 ? `${minutes % 60} min` : ''].filter(Boolean).join(' ')}`
}

/** The tracks by disc, in order. */
export const albumDiscs = (tracks: AlbumTrack[]) => [...new Set(tracks.map((t) => t.disc))].map((disc) => ({ disc, tracks: tracks.filter((t) => t.disc === disc) }))
