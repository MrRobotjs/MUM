import { ApiError, requestJson } from '../util/apiClient'
import { isDiscoverImage, parseAvailability, parseRequestState, searchText, type DiscoverAvailability, type DiscoverRequestState } from './discover'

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

/** What the Music page keeps in its address: a sort, or a search. */
export type MusicQuery = { sort?: MusicSort; q?: string }

const isMusicSort = (v: unknown): v is MusicSort => MUSIC_SORTS.some((s) => s.id === v)

/** Reads the address's query, keeping only valid values. */
export const musicSearch = (search: Record<string, unknown>): MusicQuery => {
  // A typed link may carry a title like 1989 as a number.
  const typed = typeof search.q === 'number' ? String(search.q) : search.q
  const q = typeof typed === 'string' ? searchText(typed) : null
  return { ...(isMusicSort(search.sort) && search.sort !== 'popular-week' ? { sort: search.sort } : {}), ...(q ? { q } : {}) }
}

export const albumId = (v: unknown): v is string => typeof v === 'string' && /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(v)

export const discoverMusicPath = (query: MusicQuery, page: number) =>
  `/api/discover/music?${new URLSearchParams({ ...(query.q ? { query: query.q } : { sort: query.sort ?? 'popular-week' }), page: String(page) })}`

export const discoverAlbumPath = (id: string) => `/api/discover/music/${id}`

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

export async function fetchDiscoverAlbums(path: string): Promise<DiscoverAlbums> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDiscoverAlbums(data)
}

// MusicBrainz is often too busy to search and usually answers a second later,
// so a search is repeated for a while before it counts as failed.
const SEARCH_RETRIES = 15
const SEARCH_RETRY_FOR_MS = 30_000
// Short, because MUM itself keeps its requests to MusicBrainz a second apart.
const SEARCH_RETRY_PAUSE_MS = 250

const isMusicBusy = (error: unknown) =>
  error instanceof ApiError && error.status === 503 && (error.payload as { error?: { code?: string } } | undefined)?.error?.code === 'MUSIC_BUSY'

/** Searches until MusicBrainz answers, telling onRetry which retry is next. It gives up once the search is no longer wanted. */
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
