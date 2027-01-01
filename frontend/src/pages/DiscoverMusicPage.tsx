import { useNavigate, useSearch } from '@tanstack/react-router'
import { PageHeader } from '../components/common/PageHeader'
import { AllAlbums, MusicNotice } from '../components/discover/AllAlbums'
import { BrowseMusicByGenre } from '../components/discover/BrowseByGenre'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { FilterButton } from '../components/discover/FilterButton'
import { MusicFilters } from '../components/discover/MusicFilters'
import { useDiscoverSearchInput } from '../hooks/useDiscoverSearchInput'
import { useFiltersDialog } from '../hooks/useFiltersDialog'
import { countMusicFilters, musicSearch, type MusicQuery } from '../lib/music'
import { appPaths } from '../router/appLinks'

/** Albums in one grid, sorted as chosen or searched and filtered; all of it is kept in the address. */
export const DiscoverMusicPage = () => {
  const query = musicSearch(useSearch({ strict: false }) as Record<string, unknown>)
  const navigate = useNavigate()
  const { filtering, setFiltering, opened, openFilters } = useFiltersDialog(appPaths.discoverMusic)
  const active = countMusicFilters(query)

  const show = (next: MusicQuery, replace = false) => void navigate({ to: appPaths.discoverMusic, search: musicSearch(next), replace })
  const showFiltered = (next: MusicQuery) => {
    setFiltering(false)
    if (JSON.stringify(musicSearch(next)) !== JSON.stringify(query)) show(next)
  }
  const input = useDiscoverSearchInput(query.q, (q) => show({ ...query, q }, true), 600)

  return (
    <div className="space-y-6">
      {/* On a phone the results start at the top of the screen. */}
      <div className={query.q ? 'hidden md:block' : undefined}>
        <PageHeader title="Music" description="Browse and search albums, see whether a media server already has them and request what’s missing." />
      </div>
      <div className="flex gap-2">
        <div className="min-w-0 flex-1"><DiscoverSearchField {...input} label="Search albums and artists" /></div>
        <FilterButton active={active} onClick={openFilters} />
      </div>
      {opened ? <MusicFilters key={opened} query={query} open={filtering} onOpenChange={setFiltering} onApply={showFiltered} /> : null}
      {query.genres && !query.q && query.sort?.startsWith('release-') ? <p className="text-sm text-muted-foreground">Most new albums have no genre yet, so only a few can be found by one.</p> : null}
      {/* Filters are for finding something in the whole list, so it moves to the top. */}
      {!active && !query.q ? (
        <>
          <BrowseMusicByGenre />
          <h2 className="text-xl font-semibold">All albums</h2>
        </>
      ) : null}
      <AllAlbums query={query} empty={active ? 'No albums match these filters.' : query.q ? `Nothing found for “${query.q}”.` : 'ListenBrainz lists no albums right now.'} />
      <MusicNotice />
    </div>
  )
}

export default DiscoverMusicPage
