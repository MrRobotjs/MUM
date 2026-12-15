import { useEffect, useState } from 'react'
import { useDiscoverSearch } from '../../hooks/useDiscover'
import { searchText } from '../../lib/discover'
import { DiscoverSearchField } from '../discover/DiscoverSearch'
import { Poster } from '../library/LibraryOverview'
import { Skeleton } from '@/components/ui/skeleton'

export type IssueTitleRef = { media_type: 'movie' | 'tv'; tmdb_id: number; tvdb_id?: number }
export type IssueTitleSelection = IssueTitleRef & { title: string; year: number | null; poster_url: string | null }

/** Finds a movie or show on a media server to attach to the issue. */
export const IssueTitlePicker = ({ onPick }: { onPick: (title: IssueTitleSelection) => void }) => {
  const [input, setInput] = useState('')
  const [query, setQuery] = useState<string | null>(null)
  const text = searchText(input)
  const activeQuery = text === query ? query : null
  const { search, error, loading } = useDiscoverSearch(activeQuery, 1)

  useEffect(() => {
    if (!text || text === query) return
    const timer = window.setTimeout(() => setQuery(text), 400)
    return () => window.clearTimeout(timer)
  }, [text, query])

  return (
    <div className="space-y-3">
      <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => setQuery(text)} />
      {activeQuery && error ? <p className="text-sm text-destructive">{(error as Error).message}</p> : null}
      {activeQuery && loading ? <Skeleton className="h-16 w-full rounded-lg" /> : null}
      {activeQuery && !loading && !error && search ? (
        search.results.length === 0 ? <p className="text-sm text-muted-foreground">Nothing found.</p> : (
          <ul className="max-h-80 space-y-1 overflow-y-auto rounded-lg border p-1">
            {search.results.map((t) => {
              const onServer = t.availability.length > 0
              return (
                <li key={`${t.media_type}-${t.tmdb_id}`}>
                  <button type="button" disabled={!onServer} onClick={() => onPick({ media_type: t.media_type, tmdb_id: t.tmdb_id, title: t.title, year: t.year, poster_url: t.poster_url, ...(t.tvdb_id ? { tvdb_id: t.tvdb_id } : {}) })}
                    className="flex w-full items-center gap-3 rounded-md p-2 text-left hover:bg-muted/50 disabled:cursor-not-allowed disabled:opacity-50">
                    <Poster url={t.poster_url} title={t.title} className="aspect-2/3 w-8 shrink-0" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{t.title}{t.year ? ` (${t.year})` : ''}</span>
                      <span className="block text-xs text-muted-foreground">{t.media_type === 'movie' ? 'Movie' : 'Show'}{onServer ? '' : ' · Not on a media server'}</span>
                    </span>
                  </button>
                </li>
              )
            })}
          </ul>
        )
      ) : null}
    </div>
  )
}
