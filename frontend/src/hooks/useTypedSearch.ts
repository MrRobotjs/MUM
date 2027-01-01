import { useTopicKeyword } from './useDiscover'
import { describeTitles, mergeFilters, type DescribedTitles } from '../lib/describedTitles'
import type { DiscoverBrowseQuery, DiscoverMediaType } from '../lib/discover'

export type TypedSearch = {
  /** What the words were read as, when they describe titles. */
  understood: DescribedTitles | null
  /** The title to search for; nothing when the words only describe. */
  name?: string
  /** The query's filters with the described ones. */
  filters: DiscoverBrowseQuery
  /** What the titles are about is still being looked up. */
  lookingUp: boolean
}

/**
 * Words such as "80s horror" stand for filters, which show more than a search
 * for a title with them in it. `genre` is the genre's own filter on its page:
 * a description that leaves it out, such as "no anime" there, is searched as
 * a title.
 */
export const useTypedSearch = (type: DiscoverMediaType, query: DiscoverBrowseQuery, genre?: DiscoverBrowseQuery): TypedSearch => {
  const described = query.q && !query.exact ? describeTitles(query.q, type) : null
  const merged = described ? mergeFilters(query, described.filters) : query
  const keepsGenre = !genre || ((!genre.anime || merged.anime === genre.anime) && (genre.genres ?? []).every((id) => merged.genres?.includes(id)))
  const topic = useTopicKeyword(keepsGenre ? described?.topic : undefined)
  const understood = described && keepsGenre && !(described.topic && topic === null) ? described : null
  return {
    understood,
    name: understood ? understood.name : query.q,
    filters: understood && topic ? mergeFilters(merged, { keywords: [topic] }) : understood ? merged : query,
    lookingUp: Boolean(understood?.topic && topic === undefined),
  }
}
