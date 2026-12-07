import useSWR from 'swr'
import useSWRInfinite from 'swr/infinite'
import { discoverKeywordPath, discoverPersonPath, fetchDiscoverKeywordPage, fetchDiscoverPerson, type DiscoverKeywordPage, type DiscoverMediaType, discoverCollectionPath, discoverSeasonPath, fetchDiscoverSeason, discoverDetailsPath, discoverListPath, discoverSearchPath, fetchDiscoverCollection, fetchDiscoverDetails, fetchDiscoverSearch, viewerRegion, type DiscoverListId, type DiscoverTitle } from '../lib/discover'

/** Search results for Discover; nothing is requested until there is text to search.
 * Failures are not retried: each search counts against the per-account limit. */
export const useDiscoverSearch = (query: string | null, page: number) => {
  const { data, error, isLoading } = useSWR(query ? discoverSearchPath(query, page) : null, fetchDiscoverSearch, { keepPreviousData: true, revalidateOnFocus: false, shouldRetryOnError: false })
  return { search: data, error, loading: isLoading }
}

/** One title's details for its page, with streaming services for the viewer's country. */
export const useDiscoverDetails = (title: (Pick<DiscoverTitle, 'media_type' | 'tmdb_id'> & { tvdb_id?: number | null }) | null) => {
  const { data, error, isLoading } = useSWR(title ? discoverDetailsPath(title, viewerRegion()) : null, fetchDiscoverDetails, { revalidateOnFocus: false, shouldRetryOnError: false })
  return { details: data, error, loading: isLoading }
}

/** One Discover row (Trending, Popular movies, …); lists change slowly, so they are not refreshed on focus. */
export const useDiscoverList = (list: DiscoverListId) => {
  const { data, error, isLoading } = useSWR(discoverListPath(list), fetchDiscoverSearch, { revalidateOnFocus: false, shouldRetryOnError: false })
  return { titles: data?.results, error, loading: isLoading }
}

/** A movie series and its movies, for its page. */
export const useDiscoverCollection = (id: number | null) => {
  const { data, error, isLoading } = useSWR(id ? discoverCollectionPath(id) : null, fetchDiscoverCollection, { revalidateOnFocus: false, shouldRetryOnError: false })
  return { collection: data, error, loading: isLoading }
}

/** One season's episodes, fetched only once its row is opened. */
export const useDiscoverSeason = (show: Pick<DiscoverTitle, 'tmdb_id' | 'tvdb_id'>, season: number | null) => {
  const { data, error, isLoading } = useSWR(season === null ? null : discoverSeasonPath(show, season), fetchDiscoverSeason, { revalidateOnFocus: false, shouldRetryOnError: false })
  return { season: data, error, loading: isLoading }
}

/** The movies or shows with one tag, a TMDB page at a time. */
export const useDiscoverKeyword = (keyword: number | null, type: DiscoverMediaType) => {
  const { data, error, isLoading, isValidating, size, setSize } = useSWRInfinite(
    (index: number, previous: DiscoverKeywordPage | null) => (keyword === null || (previous && previous.page >= previous.total_pages) ? null : discoverKeywordPath(keyword, type, index + 1)),
    fetchDiscoverKeywordPage, { revalidateOnFocus: false, revalidateFirstPage: false, shouldRetryOnError: false },
  )
  const last = data?.[data.length - 1]
  return {
    keyword: data?.[0]?.keyword,
    titles: data?.flatMap((page) => page.results),
    error,
    loading: isLoading,
    loadingMore: isValidating && size > (data?.length ?? 0),
    hasMore: Boolean(last && last.page < last.total_pages),
    loadMore: () => setSize(size + 1),
  }
}

/** An actor's or crew member's page. */
export const useDiscoverPerson = (id: number | null) => {
  const { data, error, isLoading } = useSWR(id ? discoverPersonPath(id) : null, fetchDiscoverPerson, { revalidateOnFocus: false, shouldRetryOnError: false })
  return { person: data, error, loading: isLoading }
}
