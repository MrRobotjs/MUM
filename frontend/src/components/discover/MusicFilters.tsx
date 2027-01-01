import { useState } from 'react'
import { faArrowDownWideShort, faCalendarDays, faCompactDisc, faMasksTheater } from '@fortawesome/free-solid-svg-icons'
import { useMusicGenrePictures, useMusicGenres } from '../../hooks/useDiscover'
import { describeGenres } from '../../lib/genrePicks'
import { ALBUM_TYPES, COMMON_GENRES, MUSIC_GENRES_MAX, MUSIC_SORTS, countMusicFilters, findGenres, genreName, spanYears, yearsSpan, type MusicQuery } from '../../lib/music'
import { decadesOn, describeDates, pickDecade, releaseDecades } from '../../lib/releaseDates'
import { FilterCheckList, FilterSection, FilterToggle } from './FilterParts'
import { FiltersDialog, SortChoices, type FilterTab } from './FiltersDialog'
import { GenreCards } from './GenreCards'
import { SearchInput } from '@/components/common/SearchInput'

/** A search through every genre MusicBrainz has; what is found joins the cards. */
const MoreGenres = ({ chosen, full, onPick }: { chosen: string[]; full: boolean; onPick: (genre: string) => void }) => {
  const [text, setText] = useState('')
  const { genres, loading, error } = useMusicGenres(text.trim() !== '')
  const found = findGenres(genres ?? [], text, chosen)
  return (
    <div className="space-y-2">
      <SearchInput value={text} onChange={setText} placeholder="Search genres, like trip hop" aria-label="Search genres" maxLength={60} disabled={full} />
      {full ? <p className="text-xs text-muted-foreground">Up to {MUSIC_GENRES_MAX} genres can be picked.</p> : null}
      {text.trim() && !full ? (
        <div className="max-h-48 overflow-y-auto rounded-md border">
          {found.length ? found.map((genre) => (
            <button key={genre} type="button" onClick={() => { onPick(genre); setText('') }} className="block w-full px-3 py-1.5 text-left text-sm hover:bg-muted focus-visible:bg-muted focus-visible:outline-none">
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

/** The Music page's sort and filters. Picks are kept here until Show Results hands them to the page. */
export const MusicFilters = ({ query, open, onOpenChange, onApply }: { query: MusicQuery; open: boolean; onOpenChange: (open: boolean) => void; onApply: (next: MusicQuery) => void }) => {
  const [draft, setDraft] = useState(query)
  const pictures = useMusicGenrePictures()
  const picks = { shown: draft.genres ?? [], hidden: draft.exclude_genres ?? [] }
  const chosen = [...picks.shown, ...picks.hidden]
  // A genre that isn't a common one has a card while it is picked.
  const cards = [...COMMON_GENRES, ...chosen.filter((genre) => !COMMON_GENRES.includes(genre)).sort()].map((id) => ({ id, name: genreName(id) }))
  const sort = draft.sort ?? 'popular-week'
  const released = yearsSpan(draft.years), decades = releaseDecades(), decadeOn = decadesOn(released, decades)
  const tabs: FilterTab[] = [
    // A search lists its most played albums first; the sorts are for browsing.
    ...(query.q ? [] : [{
      id: 'sort', label: 'Sort', icon: faArrowDownWideShort, on: sort !== 'popular-week', summary: MUSIC_SORTS.find((s) => s.id === sort)?.label,
      content: <SortChoices sorts={MUSIC_SORTS} value={sort} onChange={(id) => setDraft({ ...draft, sort: id })} />,
    }]),
    {
      id: 'type', label: 'Type', icon: faCompactDisc, on: Boolean(draft.types?.length), summary: ALBUM_TYPES.filter((t) => draft.types?.includes(t.id)).map((t) => t.name).join(', '),
      content: (
        <FilterSection title="Type">
          <FilterCheckList idPrefix="album-type" options={ALBUM_TYPES} chosen={draft.types ?? []} onChange={(types) => setDraft({ ...draft, types })} />
        </FilterSection>
      ),
    },
    {
      id: 'genres', label: 'Genres', icon: faMasksTheater, on: chosen.length > 0, summary: describeGenres(picks),
      content: <>
        <FilterSection title="Genres">
          <GenreCards genres={cards} pictures={pictures} picks={picks} max={MUSIC_GENRES_MAX} onChange={({ shown, hidden }) => setDraft({ ...draft, genres: [...shown], exclude_genres: [...hidden] })} />
        </FilterSection>
        <FilterSection title="More genres">
          <MoreGenres chosen={chosen} full={picks.shown.length >= MUSIC_GENRES_MAX} onPick={(genre) => setDraft({ ...draft, genres: [...picks.shown, genre] })} />
        </FilterSection>
      </>,
    },
    {
      id: 'release', label: 'Release', icon: faCalendarDays, on: Boolean(draft.years), summary: describeDates(released),
      content: (
        <FilterSection title="Decades">
          <div className="flex flex-wrap gap-2">
            {decades.map((d, i) => <FilterToggle key={d.label} on={decadeOn[i]} onClick={() => setDraft({ ...draft, years: spanYears(pickDecade(released, decades, i)) })}>{d.label}</FilterToggle>)}
          </div>
        </FilterSection>
      ),
    },
  ]
  return (
    <FiltersDialog open={open} onOpenChange={onOpenChange} tabs={tabs} active={countMusicFilters(draft)}
      onClear={() => setDraft({ sort: draft.sort, q: draft.q })} onApply={() => onApply(draft)} />
  )
}
