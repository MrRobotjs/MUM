import { useState } from 'react'
import { useMusicGenres } from '../../hooks/useDiscover'
import { ALBUM_TYPES, COMMON_GENRES, MUSIC_GENRES_MAX, countMusicFilters, findGenres, genreName, type MusicQuery } from '../../lib/music'
import { FilterCheckList, FilterChip, FilterSection } from './FilterParts'
import { Input } from '@/components/ui/input'
import { FilterDrawer } from '@/components/ui/side-drawer'

const COMMON = COMMON_GENRES.map((id) => ({ id, name: genreName(id) }))

/** The genres outside the common ones: those picked as chips, and a search through every genre MusicBrainz has. */
const MoreGenres = ({ chosen, full, onChange }: { chosen: string[]; full: boolean; onChange: (genres: string[]) => void }) => {
  const [text, setText] = useState('')
  const { genres, loading, error } = useMusicGenres(text.trim() !== '')
  const found = findGenres(genres ?? [], text, chosen)
  const picked = chosen.filter((genre) => !COMMON_GENRES.includes(genre))
  return (
    <div className="space-y-2">
      {picked.length ? (
        <div className="flex flex-wrap gap-1.5">
          {picked.map((genre) => <FilterChip key={genre} label={genreName(genre)} onRemove={() => onChange(chosen.filter((c) => c !== genre))} />)}
        </div>
      ) : null}
      <Input value={text} onChange={(e) => setText(e.target.value)} placeholder="Search genres, like trip hop" aria-label="Search genres" maxLength={60} disabled={full} />
      {full ? <p className="text-xs text-muted-foreground">Up to {MUSIC_GENRES_MAX} genres can be picked.</p> : null}
      {text.trim() && !full ? (
        <div className="max-h-48 overflow-y-auto rounded-md border">
          {found.length ? found.map((genre) => (
            <button key={genre} type="button" onClick={() => { onChange([...chosen, genre]); setText('') }} className="block w-full px-3 py-1.5 text-left text-sm hover:bg-muted focus-visible:bg-muted focus-visible:outline-none">
              {genreName(genre)}
            </button>
          )) : loading ? <p className="px-3 py-1.5 text-sm text-muted-foreground">Searching…</p>
            : error ? <p className="px-3 py-1.5 text-sm text-destructive">{error instanceof Error ? error.message : 'The search failed.'}</p>
            : <p className="px-3 py-1.5 text-sm text-muted-foreground">Nothing found</p>}
        </div>
      ) : null}
    </div>
  )
}

/** The Music page's filter panel. Every change is written straight to the page's address, so the grid starts again from the first page. */
export const MusicFilters = ({ query, open, onOpenChange, onChange }: { query: MusicQuery; open: boolean; onOpenChange: (open: boolean) => void; onChange: (next: MusicQuery) => void }) => {
  const genres = query.genres ?? []
  const setGenres = (next: string[]) => onChange({ ...query, genres: next.slice(0, MUSIC_GENRES_MAX) })
  return (
    <FilterDrawer open={open} onOpenChange={onOpenChange} active={countMusicFilters(query)} onClear={() => onChange({ ...query, types: undefined, genres: undefined })}>
      <div className="space-y-6">
        <FilterSection title="Type">
          <FilterCheckList idPrefix="album-type" options={ALBUM_TYPES} chosen={query.types ?? []} onChange={(types) => onChange({ ...query, types })} />
        </FilterSection>
        <FilterSection title="Genres">
          <FilterCheckList idPrefix="album-genre" options={COMMON} chosen={genres} onChange={setGenres} />
        </FilterSection>
        <FilterSection title="More genres">
          <MoreGenres chosen={genres} full={genres.length >= MUSIC_GENRES_MAX} onChange={setGenres} />
        </FilterSection>
      </div>
    </FilterDrawer>
  )
}
