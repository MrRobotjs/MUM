import { useEffect, useRef, useState } from 'react'
import useSWR from 'swr'
import useSWRInfinite from 'swr/infinite'
import { discoverKeywordPath, discoverPersonPath, fetchDiscoverKeywordPage, fetchDiscoverPerson, type DiscoverKeywordPage, type DiscoverMediaType, discoverCollectionPath, discoverSeasonPath, fetchDiscoverSeason, discoverDetailsPath, discoverListPath, discoverSearchPath, fetchDiscoverCollection, fetchDiscoverDetails, fetchDiscoverSearch, type DiscoverListId, type DiscoverTitle, discoverBrowsePath, countActiveFilters, filteredSearchPath, type DiscoverBrowseQuery, type DiscoverSearch, fetchDiscoverChoices, fetchDiscoverLanguages, fetchDiscoverRatings, fetchDiscoverStreamingServices, fetchDiscoverCountries, fetchGenrePictures, fetchDiscoverGenre, genreFilter } from '../lib/discover'
import { useAccountDisplay } from './useAccountDisplay'
import { topicKeyword } from '../lib/describedTitles'
import type { PopularService } from '../lib/streamingServices'
import { MUSIC_GENRES_PATH, MUSIC_GENRE_PICTURES_PATH, fetchMusicGenrePictures, albumArtistsPath, countMusicFilters, discoverAlbumPath, discoverMusicPath, fetchAlbumArtists, fetchDiscoverAlbum, fetchDiscoverAlbums, fetchMoreAlbums, fetchMusicGenreRows, fetchMusicGenres, moreAlbumsPath, musicGenreRowsPath, searchAlbums, type DiscoverAlbums, type MusicQuery } from '../lib/music'

// Signed Discover image links expire after 10-15 minutes; revalidating on
// focus after 10 minutes refreshes stale URLs when returning to an idle tab.
const DISCOVER_FOCUS_THROTTLE_MS = 10 * 60 * 1000

/** Search results for Discover; nothing is requested until there is text to search.
 * Failures are not retried: each search counts against the per-account limit. */
export const useDiscoverSearch = (query: string | null, page: number) => {
  const { data, error, isLoading } = useSWR(query ? discoverSearchPath(query, page) : null, fetchDiscoverSearch, { keepPreviousData: true, focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { search: data, error, loading: isLoading }
}

/** One title's details for its page, with streaming services for the viewer's country. */
export const useDiscoverDetails = (title: (Pick<DiscoverTitle, 'media_type' | 'tmdb_id'> & { tvdb_id?: number | null }) | null) => {
  const { country } = useAccountDisplay()
  const { data, error, isLoading } = useSWR(title && country ? discoverDetailsPath(title, country) : null, fetchDiscoverDetails, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { details: data, error, loading: isLoading || Boolean(title && !country) }
}

/** One Discover row (Trending, Popular movies, …); lists change slowly, so they only refresh on focus once image links approach expiry. */
export const useDiscoverList = (list: DiscoverListId) => {
  const { data, error, isLoading } = useSWR(discoverListPath(list), fetchDiscoverSearch, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { titles: data?.results, error, loading: isLoading }
}

/** What a page of posters needs from pages fetched one after another. */
const pagedTitles = (data: { page: number; total_pages: number; results: DiscoverTitle[] }[] | undefined, isValidating: boolean, size: number, setSize: (size: number) => unknown) => ({
  // A list that changes between two pages can name a title twice.
  titles: data && [...new Map(data.flatMap((page) => page.results).map((title) => [`${title.media_type}-${title.tmdb_id}`, title])).values()], ...paging(data, isValidating, size, setSize),
})

/** Where a list fetched page after page stands, and how to go on. */
const paging = (data: { page: number; total_pages: number }[] | undefined, isValidating: boolean, size: number, setSize: (size: number) => unknown) => {
  const last = data?.[data.length - 1]
  return {
    loadingMore: isValidating && size > (data?.length ?? 0),
    hasMore: Boolean(last && last.page < last.total_pages),
    loadMore: () => void setSize(size + 1),
    // The page that failed has nothing cached, so keeping the size asks for it again.
    retry: () => void setSize(size),
  }
}

/** A Discover row's whole list (Trending, …), a TMDB page at a time. */
export const useDiscoverListPages = (list: DiscoverListId | null) => {
  const { data, error, isLoading, isValidating, size, setSize } = useSWRInfinite(
    (index: number, previous: DiscoverSearch | null) => (list === null || (previous && previous.page >= previous.total_pages) ? null : discoverListPath(list, index + 1)),
    fetchDiscoverSearch, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, revalidateFirstPage: false, shouldRetryOnError: false },
  )
  return { ...pagedTitles(data, isValidating, size, setSize), error, loading: isLoading }
}

/** Fewer matches than this in one answer means looking further is left to the viewer. */
const FEW_MATCHES = 5

/**
 * Everything a search finds among movies and shows, or one of the two, a page
 * at a time. With filters an answer covers several of TMDB's pages.
 */
export const useDiscoverSearchPages = (query: string | null, type?: DiscoverMediaType, filters?: DiscoverBrowseQuery) => {
  const filtered = type !== undefined && filters !== undefined && countActiveFilters(filters) > 0
  const { data, error, isLoading, isValidating, size, setSize } = useSWRInfinite(
    (index: number, previous: DiscoverSearch | null) => (query === null || (previous && previous.page >= previous.total_pages) ? null
      : filtered ? filteredSearchPath(query, previous ? previous.page + 1 : 1, type, filters) : discoverSearchPath(query, index + 1, type)),
    fetchDiscoverSearch, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, revalidateFirstPage: false, shouldRetryOnError: false },
  )
  const last = data?.[data.length - 1]
  return { ...pagedTitles(data, isValidating, size, setSize), few: filtered && last !== undefined && last.results.length < FEW_MATCHES, searchedPages: last?.page ?? 0, source: data?.[0]?.source, error, loading: isLoading }
}

/** TMDB's keyword for what titles are about; null when it has none, undefined while it is looked up. */
export const useTopicKeyword = (topic: string | undefined) => {
  const { data, error } = useSWR(topic ? `/api/discover/keywords?${new URLSearchParams({ query: topic })}` : null, fetchDiscoverChoices, LOOKUP_OPTIONS)
  return error ? null : topic && data ? topicKeyword(topic, data) : undefined
}

/** Every movie or TV show TMDB has, sorted as asked, a page at a time. A new sort starts again at page 1. */
export const useDiscoverBrowse = (type: DiscoverMediaType, query: DiscoverBrowseQuery) => {
  const { country } = useAccountDisplay()
  const { data, error, isLoading, isValidating, size, setSize } = useSWRInfinite(
    (index: number, previous: DiscoverSearch | null) => (!country || (previous && previous.page >= previous.total_pages) ? null : discoverBrowsePath(type, query, index + 1, country)),
    fetchDiscoverSearch, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, revalidateFirstPage: false, shouldRetryOnError: false },
  )
  return { ...pagedTitles(data, isValidating, size, setSize), error, loading: isLoading || !country }
}

/** The Music page's albums, sorted or searched, a page at a time. A search counts its retries while MusicBrainz is busy. Null asks for nothing. */
export const useDiscoverMusic = (query: MusicQuery | null) => {
  const q = query?.q
  // A search and a filter can both take a few tries.
  const slow = query && (q || countMusicFilters(query)) ? discoverMusicPath(query, 1) : undefined
  const [retried, setRetried] = useState<{ of?: string; count: number }>({ count: 0 })
  // Only what is on screen is worth repeating.
  const current = useRef<string>(undefined)
  useEffect(() => {
    current.current = slow
    return () => { current.current = undefined }
  }, [slow])
  const search = (path: string) => {
    setRetried({ of: slow, count: 0 })
    return searchAlbums(path, (count) => setRetried({ of: slow, count }), () => current.current === slow)
  }
  const { data, error, isLoading, isValidating, size, setSize } = useSWRInfinite(
    (index: number, previous: DiscoverAlbums | null) => (!query || (previous && previous.page >= previous.total_pages) ? null : discoverMusicPath(query, index + 1)),
    slow ? search : fetchDiscoverAlbums, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, revalidateFirstPage: false, shouldRetryOnError: false },
  )
  // A chart that moves on between two pages can list an album twice.
  const albums = data && [...new Map(data.flatMap((page) => page.results).map((album) => [album.id, album])).values()]
  return { albums, ...paging(data, isValidating, size, setSize), error, loading: isLoading, retries: retried.of === slow ? retried.count : 0 }
}

/** One album with its tracks, for its page. */
export const useDiscoverAlbum = (id: string | null) => {
  const { data, error, isLoading } = useSWR(id ? discoverAlbumPath(id) : null, fetchDiscoverAlbum, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { album: data, error, loading: isLoading }
}

const MEMBERS_RETRIES = 4
const MEMBERS_RETRY_MS = 8000

/** Who made an album, for its page. The first answer can take a few seconds; members it is missing are asked for again. */
export const useAlbumArtists = (id: string) => {
  const [tried, setTried] = useState(0)
  const { data, isLoading, mutate } = useSWR(albumArtistsPath(id), fetchAlbumArtists, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  const again = data?.complete === false && tried < MEMBERS_RETRIES
  useEffect(() => {
    if (!again) return
    const timer = setTimeout(() => { void mutate().finally(() => setTried((n) => n + 1)) }, MEMBERS_RETRY_MS)
    return () => clearTimeout(timer)
  }, [again, tried, mutate])
  return { artists: data?.artists, loading: isLoading }
}

/** Other albums by an album's artist, for its page. */
export const useMoreAlbums = (id: string) => {
  const { data } = useSWR(moreAlbumsPath(id), fetchMoreAlbums, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { more: data }
}

// The filter panel's choices change rarely: once fetched, they are reused for the rest of the session.
const LOOKUP_OPTIONS = { revalidateOnFocus: false, revalidateIfStale: false, shouldRetryOnError: false } as const

/** The genres of movies or TV shows. */
export const useDiscoverGenres = (type: DiscoverMediaType) => useSWR(`/api/discover/genres/${type}`, fetchDiscoverChoices, LOOKUP_OPTIONS)

/** Everything on a genre's page in one answer. */
export const useDiscoverGenre = (type: DiscoverMediaType, genre: string | null) => {
  const { data, error, mutate } = useSWR(genre ? [`/api/discover/genres/${type}/${genre}`, type] as const : null, fetchDiscoverGenre, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { page: data, error, retry: () => void mutate() }
}

/** The genre cards' pictures. Their links are signed, so they refresh like posters. */
export const useGenrePictures = (type: DiscoverMediaType) =>
  useSWR(`/api/discover/genres/${type}/pictures`, fetchGenrePictures, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false }).data

/** The music genre cards' covers. */
export const useMusicGenrePictures = () =>
  useSWR(MUSIC_GENRE_PICTURES_PATH, fetchMusicGenrePictures, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false }).data

// Reading the charts for the first time takes a minute or two, and each
// answer waits a few seconds for more of them.
const GENRE_ROWS_RETRIES = 30
const GENRE_ROWS_RETRY_MS = 1000

/** A music genre's rows; those still being put together are asked for again. */
export const useMusicGenreRows = (genre: string) => {
  const [tried, setTried] = useState(0)
  const { data, error, mutate } = useSWR(musicGenreRowsPath(genre), fetchMusicGenreRows, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  const again = data?.complete === false && !error && tried < GENRE_ROWS_RETRIES
  useEffect(() => {
    if (!again) return
    const timer = setTimeout(() => { void mutate().catch(() => {}).finally(() => setTried((n) => n + 1)) }, GENRE_ROWS_RETRY_MS)
    return () => clearTimeout(timer)
  }, [again, tried, mutate])
  return { rows: data?.rows, more: !error && (!data || again), error, retry: () => { setTried(0); void mutate() } }
}

/** Every genre music can be filtered by; asked for once somebody searches them. */
export const useMusicGenres = (wanted: boolean) => {
  const { data, error, isLoading } = useSWR(wanted ? MUSIC_GENRES_PATH : null, fetchMusicGenres, LOOKUP_OPTIONS)
  return { genres: data, error, loading: isLoading }
}

/** Original languages for the filters, by name. */
export const useDiscoverLanguages = () => useSWR('/api/discover/languages', fetchDiscoverLanguages, LOOKUP_OPTIONS).data

/** Content ratings in the viewer's country, mildest first. */
export const useDiscoverRatings = (type: DiscoverMediaType) => {
  const { country } = useAccountDisplay()
  return useSWR(country ? `/api/discover/certifications/${type}?region=${country}` : null, fetchDiscoverRatings, LOOKUP_OPTIONS).data
}

/** The countries streaming services can be picked for, by name. */
export const useDiscoverCountries = () => useSWR('/api/discover/regions', fetchDiscoverCountries, LOOKUP_OPTIONS).data

/** Streaming services in a country, the most shown first. Their logos are signed links, so they refresh like posters. */
export const useDiscoverStreamingServices = (type: DiscoverMediaType, country: string | null) =>
  useSWR(country ? `/api/discover/providers/${type}?region=${country}` : null, fetchDiscoverStreamingServices, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false }).data

/** The ten most popular movies or TV shows on a streaming service in the viewer's country, of one genre when asked. */
export const usePopularOnStreaming = (type: DiscoverMediaType, service: PopularService, genre?: number) => {
  const { country } = useAccountDisplay()
  const { data, error } = useSWR(country ? discoverBrowsePath(type, { ...(genre ? genreFilter(genre) : {}), providers: service.providers }, 1, country) : null, fetchDiscoverSearch, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { titles: data?.results.slice(0, 10), error }
}

const FIND_PAUSE_MS = 300

/** Studios or keywords matching what is typed, asked for once typing pauses; nothing is asked for until there is text. */
export const useDiscoverFind = (kind: 'companies' | 'keywords', query: string) => {
  const text = query.trim()
  const [asked, setAsked] = useState(text)
  useEffect(() => {
    const timer = setTimeout(() => setAsked(text), FIND_PAUSE_MS)
    return () => clearTimeout(timer)
  }, [text])
  const { data, error, isLoading } = useSWR(asked ? `/api/discover/${kind}?${new URLSearchParams({ query: asked })}` : null, fetchDiscoverChoices, { ...LOOKUP_OPTIONS, keepPreviousData: true })
  return { found: text ? data : undefined, searching: text !== asked || isLoading, error: text && text === asked ? error : undefined }
}

/** A movie series and its movies, for its page. */
export const useDiscoverCollection = (id: number | null) => {
  const { data, error, isLoading } = useSWR(id ? discoverCollectionPath(id) : null, fetchDiscoverCollection, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { collection: data, error, loading: isLoading }
}

/** One season's episodes, fetched only once its row is opened. */
export const useDiscoverSeason = (show: Pick<DiscoverTitle, 'tmdb_id' | 'tvdb_id'>, season: number | null) => {
  const { data, error, isLoading } = useSWR(season === null ? null : discoverSeasonPath(show, season), fetchDiscoverSeason, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { season: data, error, loading: isLoading }
}

/** The movies or shows with one tag, a TMDB page at a time. */
export const useDiscoverKeyword = (keyword: number | null, type: DiscoverMediaType) => {
  const { data, error, isLoading, isValidating, size, setSize } = useSWRInfinite(
    (index: number, previous: DiscoverKeywordPage | null) => (keyword === null || (previous && previous.page >= previous.total_pages) ? null : discoverKeywordPath(keyword, type, index + 1)),
    fetchDiscoverKeywordPage, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, revalidateFirstPage: false, shouldRetryOnError: false },
  )
  return { ...pagedTitles(data, isValidating, size, setSize), keyword: data?.[0]?.keyword, error, loading: isLoading }
}

/** An actor's or crew member's page. */
export const useDiscoverPerson = (id: number | null) => {
  const { data, error, isLoading } = useSWR(id ? discoverPersonPath(id) : null, fetchDiscoverPerson, { focusThrottleInterval: DISCOVER_FOCUS_THROTTLE_MS, shouldRetryOnError: false })
  return { person: data, error, loading: isLoading }
}
