import { useEffect, useState } from 'react'
import { useDiscoverMusic, useDiscoverSearch } from '../../hooks/useDiscover'
import { searchText, type DiscoverAvailability } from '../../lib/discover'
import { titleName, type DescribedTitleRef } from '../../lib/requests'
import { DiscoverSearchField } from '../discover/DiscoverSearch'
import { Poster } from '../library/LibraryOverview'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

export type IssueTitleSelection = DescribedTitleRef & { title: string; artist?: string | null; year: number | null; poster_url: string | null }

type FoundTitle = { title: IssueTitleSelection; type: string; availability: DiscoverAvailability[] }

const FoundTitles = ({ found, error, loading, onPick }: { found: FoundTitle[] | undefined; error: unknown; loading: boolean; onPick: (title: IssueTitleSelection) => void }) => {
  if (error) return <p className="text-sm text-destructive">{(error as Error).message}</p>
  if (loading || !found) return <Skeleton className="h-16 w-full rounded-lg" />
  if (found.length === 0) return <p className="text-sm text-muted-foreground">Nothing found.</p>
  return (
    <ul className="max-h-80 space-y-1 overflow-y-auto rounded-lg border p-1">
      {found.map(({ title, type, availability }) => {
        const onServer = availability.length > 0
        return (
          <li key={title.media_type === 'album' ? title.album_id : `${title.media_type}-${title.tmdb_id}`}>
            <button type="button" disabled={!onServer} onClick={() => onPick(title)}
              className="flex w-full items-center gap-3 rounded-md p-2 text-left hover:bg-muted/50 disabled:cursor-not-allowed disabled:opacity-50">
              <Poster url={title.poster_url} title={title.title} className={cn('w-8 shrink-0', title.media_type === 'album' ? 'aspect-square' : 'aspect-2/3')} />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium">{titleName(title)}</span>
                <span className="block text-xs text-muted-foreground">{type}{onServer ? '' : ' · Not on a media server'}</span>
              </span>
            </button>
          </li>
        )
      })}
    </ul>
  )
}

type ResultsProps = { query: string; onPick: (title: IssueTitleSelection) => void }

const TitleResults = ({ query, onPick }: ResultsProps) => {
  const { search, error, loading } = useDiscoverSearch(query, 1)
  return <FoundTitles error={error} loading={loading} onPick={onPick} found={search?.results.map((t) => ({
    title: { media_type: t.media_type, tmdb_id: t.tmdb_id, title: t.title, year: t.year, poster_url: t.poster_url, ...(t.tvdb_id ? { tvdb_id: t.tvdb_id } : {}) },
    type: t.media_type === 'movie' ? 'Movie' : 'Show', availability: t.availability,
  }))} />
}

const AlbumResults = ({ query, onPick }: ResultsProps) => {
  const { albums, error, loading } = useDiscoverMusic({ q: query })
  return <FoundTitles error={error} loading={loading} onPick={onPick} found={albums?.map((a) => ({
    title: { media_type: 'album', album_id: a.id, title: a.title, artist: a.artist, year: a.year, poster_url: a.cover_url }, type: a.type || 'Album', availability: a.availability,
  }))} />
}

/** Finds a movie, show or album on a media server to attach to the issue. */
export const IssueTitlePicker = ({ onPick }: { onPick: (title: IssueTitleSelection) => void }) => {
  const [kind, setKind] = useState<'titles' | 'albums'>('titles')
  const [input, setInput] = useState('')
  const [query, setQuery] = useState<string | null>(null)
  const text = searchText(input)
  const Results = kind === 'albums' ? AlbumResults : TitleResults

  useEffect(() => {
    if (!text || text === query) return
    const timer = window.setTimeout(() => setQuery(text), 400)
    return () => window.clearTimeout(timer)
  }, [text, query])

  return (
    <div className="space-y-3">
      <Tabs value={kind} onValueChange={(next) => setKind(next as typeof kind)}>
        <TabsList aria-label="What to search">
          <TabsTrigger value="titles">Movies and shows</TabsTrigger>
          <TabsTrigger value="albums">Albums</TabsTrigger>
        </TabsList>
      </Tabs>
      <DiscoverSearchField size="default" value={input} onChange={setInput} onSubmit={() => setQuery(text)} label={kind === 'albums' ? 'Search albums and artists' : 'Search movies and shows'} />
      {query !== null && query === text ? <Results key={query} query={query} onPick={onPick} /> : null}
    </div>
  )
}
