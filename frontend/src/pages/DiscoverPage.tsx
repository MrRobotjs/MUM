import { useEffect, useEffectEvent, useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { PageHeader } from '../components'
import { DiscoverRowItem } from '../components/discover/DiscoverPosters'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { DiscoverSearchResults } from '../components/discover/DiscoverSearchResults'
import { DISCOVER_LIST_ICONS } from '../components/discover/DiscoverPagedGrid'
import { useDiscoverList } from '../hooks/useDiscover'
import { DISCOVER_LISTS, searchText, type DiscoverListId } from '../lib/discover'
import { discoverSearchAddress, type DiscoverSearchType } from '../lib/discoverSearch'
import { PosterCarousel } from '../components/library/LibraryOverview'
import { appLinks, appPaths } from '../router/appLinks'

// Movies and shows are searched once typing pauses; music waits this much
// longer, because MusicBrainz answers only about one search a second.
const SEARCH_PAUSE_MS = 400
const MUSIC_PAUSE_MS = 400

/** One row of posters from a TMDB list; hidden when the list can't be loaded. */
const DiscoverRow = ({ list }: { list: typeof DISCOVER_LISTS[number] }) => {
  const { titles, error } = useDiscoverList(list.id as DiscoverListId)
  if (error || (titles && titles.length === 0)) return null
  return (
    <PosterCarousel icon={DISCOVER_LIST_ICONS[list.id]} title={list.title} label={list.title.toLowerCase()} to={appLinks.discoverList(list.id)}
      empty={!titles ? <p className="text-sm text-muted-foreground">Loading…</p> : undefined}>
      {titles?.map((title) => <DiscoverRowItem key={`${title.media_type}-${title.tmdb_id}`} title={title} />)}
    </PosterCarousel>
  )
}

/**
 * Discover: search movies, shows and music, see which media servers already
 * have them and request what's missing. Open to every signed-in account;
 * requests need the permission for their kind.
 */
export const DiscoverPage = () => {
  const { q, type } = discoverSearchAddress(useSearch({ strict: false }) as Record<string, unknown>)
  const navigate = useNavigate()
  const query = q ?? null
  const [input, setInput] = useState(q ?? '')
  const [seen, setSeen] = useState(q)
  // Back and Forward change the search in the address; the box follows.
  if (seen !== q) {
    setSeen(q)
    if (searchText(input) !== query) setInput(q ?? '')
  }
  const [musicQuery, setMusicQuery] = useState(query)
  useEffect(() => {
    const timer = window.setTimeout(() => setMusicQuery(query), MUSIC_PAUSE_MS)
    return () => window.clearTimeout(timer)
  }, [query])
  // The rows share their requests with this one; without TMDB they all fail.
  const trending = useDiscoverList('trending')

  const show = (next: string | null, nextType?: DiscoverSearchType) =>
    void navigate({ to: appPaths.discover, search: next ? { q: next, ...(nextType ? { type: nextType } : {}) } : {}, replace: true })
  const runSearch = (text: string) => {
    const next = searchText(text)
    if (next !== query) show(next, type)
  }
  // Search once typing pauses.
  const searchLater = useEffectEvent(runSearch)
  useEffect(() => {
    const timer = window.setTimeout(() => searchLater(input), SEARCH_PAUSE_MS)
    return () => window.clearTimeout(timer)
  }, [input])

  return (
    <div className="space-y-6">
      {/* On a phone the results start at the top of the screen. */}
      <div className={query ? 'hidden md:block' : undefined}>
        <PageHeader title="Discover" description="Browse and search movies, shows and music, see whether a media server already has them and request what’s missing." />
      </div>

      <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => runSearch(input)} autoFocus />

      {query ? (
        <DiscoverSearchResults query={query} musicQuery={musicQuery} type={type} onType={(next) => show(query, next)} />
      ) : trending.error ? (
        <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">Type a title to search.</div>
      ) : (
        <div className="space-y-6">
          {DISCOVER_LISTS.map((list) => <DiscoverRow key={list.id} list={list} />)}
        </div>
      )}

      {!query && trending.titles ? (
        <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
      ) : null}
    </div>
  )
}

export default DiscoverPage
