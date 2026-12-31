import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDown, faArrowDownWideShort, faArrowUp, faCalendarDays, faChevronDown, faCircleInfo, faMasksTheater, faStar, faTags, faTv, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useDiscoverCountries, useDiscoverFind, useDiscoverGenres, useDiscoverLanguages, useDiscoverRatings, useDiscoverStreamingServices, useGenrePictures } from '../../hooks/useDiscover'
import { ANIME, browseSorts, countActiveFilters, languageName, searchableFilters, withoutSearchableFilters, viewerRegion, type DiscoverBrowseQuery, type DiscoverChoice, type DiscoverLanguage, type DiscoverMediaType } from '../../lib/discover'
import { describeGenres } from '../../lib/genrePicks'
import { RELEASE_STATUSES, decadesOn, describeDates, pickDecade, pickRelease, releaseDecades, tidyRelease, type ReleaseDates } from '../../lib/releaseDates'
import { FilterCheckList, FilterChip, FilterSection, FilterToggle } from './FilterParts'
import { FiltersDialog, SortChoices, type FilterTab } from './FiltersDialog'
import { GenreCards } from './GenreCards'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { RangeSlider } from '@/components/ui/slider'
import { cn } from '@/lib/utils'
import { SearchInput } from '@/components/common/SearchInput'

const TV_STATUSES = ['Returning Series', 'Planned', 'In Production', 'Ended', 'Cancelled', 'Pilot']
// Streaming services past this many wait behind Show More.
const SERVICES_SHOWN = 24

/**
 * A two-thumb slider that writes its range once it's let go; a thumb at its
 * end means no limit on that side. With `open`, the top end reads "400+"
 * because titles above it are included.
 */
const RangeFilter = ({ min, max, step, low, high, open, unit, labels, describe, onChange }: {
  min: number; max: number; step: number; low?: number; high?: number; open?: boolean; unit: string; labels: [string, string]
  describe: (low: string, high: string) => string; onChange: (low?: number, high?: number) => void
}) => {
  const saved: [number, number] = [low ?? min, high ?? max]
  const [moving, setMoving] = useState<[number, number] | null>(null)
  const shown = moving ?? saved
  const top = (v: number) => (open && v === max ? `${v}+` : String(v))
  return (
    <div className="space-y-2">
      <RangeSlider min={min} max={max} step={step} value={shown} labels={labels} onValueChange={setMoving}
        valueText={(v) => (open && v === max) || v === min ? 'No limit' : `${v} ${unit}`}
        onValueCommit={(v) => { setMoving(null); onChange(v[0] === min ? undefined : v[0], v[1] === max ? undefined : v[1]) }} />
      <p className="text-xs text-muted-foreground">{describe(String(shown[0]), top(shown[1]))}</p>
    </div>
  )
}

/**
 * Pick any number of original languages: the picked ones sit in the box as
 * chips, and typing narrows the list below it. Titles in any of them are shown.
 */
const LanguagePicker = ({ languages, chosen, onChange }: { languages?: DiscoverLanguage[]; chosen: string[]; onChange: (codes: string[]) => void }) => {
  const listId = useId()
  const input = useRef<HTMLInputElement>(null)
  const [text, setText] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const name = (code: string) => languages?.find((l) => l.code === code)?.name ?? code
  const words = text.trim().toLowerCase()
  const options = (languages ?? []).filter((l) => !chosen.includes(l.code) && (!words || l.name.toLowerCase().includes(words)))
  const pick = (code: string) => {
    onChange([...chosen, code].slice(0, 20))
    setText('')
    setActive(0)
  }
  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setOpen(true)
      setActive((i) => Math.max(0, Math.min(options.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1))))
    } else if (e.key === 'Enter' && open && options[active]) {
      e.preventDefault()
      pick(options[active].code)
    } else if (e.key === 'Escape' && open) {
      setOpen(false)
    } else if (e.key === 'Backspace' && !text && chosen.length) {
      onChange(chosen.slice(0, -1))
    }
  }
  return (
    <div className="relative">
      <div className="flex min-h-9 w-full items-center gap-1 rounded-md border border-input bg-transparent py-1 pr-1 pl-2 shadow-xs focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50">
        <div className="flex flex-1 flex-wrap items-center gap-1.5">
          {chosen.map((code) => <FilterChip key={code} label={name(code)} onRemove={() => onChange(chosen.filter((c) => c !== code))} />)}
          <input ref={input} role="combobox" aria-label="Original language" aria-expanded={open} aria-controls={listId} aria-autocomplete="list"
            aria-activedescendant={open && options[active] ? `${listId}-${options[active].code}` : undefined}
            value={text} maxLength={60} placeholder={chosen.length ? '' : 'Any language'}
            className="min-w-24 flex-1 bg-transparent py-0.5 text-base outline-none md:text-sm placeholder:text-muted-foreground"
            onChange={(e) => { setText(e.target.value); setActive(0); setOpen(true) }}
            onFocus={() => setOpen(true)} onBlur={() => setOpen(false)} onKeyDown={onKeyDown} />
        </div>
        {chosen.length ? (
          <Button type="button" variant="ghost" size="icon-sm" aria-label="Clear languages" onClick={() => onChange([])}>
            <FontAwesomeIcon icon={faXmark} />
          </Button>
        ) : null}
        <Button type="button" variant="ghost" size="icon-sm" aria-label={open ? 'Hide languages' : 'Show languages'} tabIndex={-1}
          onMouseDown={(e) => e.preventDefault()} onClick={() => { setOpen(!open); input.current?.focus() }}>
          <FontAwesomeIcon icon={faChevronDown} />
        </Button>
      </div>
      {open ? (
        <div id={listId} role="listbox" aria-label="Languages" aria-multiselectable
          className="absolute inset-x-0 top-full z-10 mt-1 max-h-60 overflow-y-auto rounded-md border bg-surface-raised text-surface-raised-foreground shadow-md">
          {!languages ? <p className="px-3 py-1.5 text-sm text-muted-foreground">Loading…</p>
            : options.length ? options.map((l, i) => (
              <div key={l.code} id={`${listId}-${l.code}`} role="option" aria-selected={false}
                onMouseDown={(e) => e.preventDefault()} onClick={() => pick(l.code)} onMouseEnter={() => setActive(i)}
                className={cn('cursor-pointer px-3 py-1.5 text-sm', i === active && 'bg-muted')}>
                {l.name}
              </div>
            )) : <p className="px-3 py-1.5 text-sm text-muted-foreground">Nothing found</p>}
        </div>
      ) : null}
    </div>
  )
}

// The names of what was picked, for when a tab or the dialog is opened again.
const pickedNames = new Map<string, string>()

/** Search TMDB for studios or keywords and pick from what it finds. */
const FindFilter = ({ kind, label, chosen, single, onChange }: { kind: 'companies' | 'keywords'; label: string; chosen: number[]; single?: boolean; onChange: (ids: number[]) => void }) => {
  const [text, setText] = useState('')
  const { found, searching, error } = useDiscoverFind(kind, text)
  const pick = (choice: DiscoverChoice) => {
    pickedNames.set(`${kind}/${choice.id}`, choice.name)
    onChange(single ? [choice.id] : [...new Set([...chosen, choice.id])].slice(0, 20))
    setText('')
  }
  return (
    <div className="space-y-2">
      {chosen.length ? (
        <div className="flex flex-wrap gap-1.5">
          {chosen.map((id) => (
            <FilterChip key={id} label={pickedNames.get(`${kind}/${id}`) ?? `${kind === 'companies' ? 'Studio' : 'Keyword'} ${id}`} onRemove={() => onChange(chosen.filter((c) => c !== id))} />
          ))}
        </div>
      ) : null}
      <SearchInput value={text} onChange={setText} placeholder={`Search ${label.toLowerCase()}`} aria-label={`Search ${label.toLowerCase()}`} maxLength={100} />
      {text.trim() ? (
        <div className="max-h-48 overflow-y-auto rounded-md border">
          {found?.length ? found.map((choice) => (
            <button key={choice.id} type="button" onClick={() => pick(choice)} className="block w-full px-3 py-1.5 text-left text-sm hover:bg-muted focus-visible:bg-muted focus-visible:outline-none">
              {choice.name}
            </button>
          )) : searching ? <p className="px-3 py-1.5 text-sm text-muted-foreground">Searching…</p>
            : error ? <p className="px-3 py-1.5 text-sm text-destructive">{error instanceof Error ? error.message : 'The search failed.'}</p>
            : <p className="px-3 py-1.5 text-sm text-muted-foreground">Nothing found</p>}
        </div>
      ) : null}
    </div>
  )
}

/** Filters a search can't use: they stay as picked, dimmed, until it is cleared. */
const BrowsingOnly = ({ searching, children }: { searching: boolean; children: ReactNode }) => searching ? (
  <div className="space-y-3">
    <p className="text-sm text-muted-foreground">This doesn’t work during a search. Clear the search to use it.</p>
    <div inert className="space-y-6 opacity-50">{children}</div>
  </div>
) : children

/** TMDB's genres with anime after animation. */
const withAnime = (genres: readonly DiscoverChoice[]) => genres.flatMap((genre) => (genre.name === 'Animation' ? [genre, ANIME] : [genre]))

/** "R" for one pick, "3 ratings" for more. */
const describePicks = <T,>(picks: readonly T[] | undefined, many: string, name?: (pick: T) => string | null) => {
  if (!picks?.length) return ''
  return picks.length === 1 && name ? name(picks[0]) ?? '' : `${picks.length} ${picks.length === 1 ? many.slice(0, -1) : many}`
}
/** "60–120 min", "60+ min" or "Up to 120 min"; empty without a limit. */
const describeRange = (low: number | undefined, high: number | undefined, unit = '') =>
  low !== undefined && high !== undefined ? `${low}–${high}${unit}` : low !== undefined ? `${low}+${unit}` : high !== undefined ? `Up to ${high}${unit}` : ''
const inWords = (...parts: string[]) => parts.filter(Boolean).join(', ')

/** The Movies and TV Shows pages' sort and filters. Picks are kept here until Show Results hands them to the page. */
export const DiscoverFilters = ({ type, query, searching, open, onOpenChange, onApply }: {
  type: DiscoverMediaType; query: DiscoverBrowseQuery
  /** The page shows a search, which can't use every filter. */
  searching: boolean; open: boolean; onOpenChange: (open: boolean) => void; onApply: (next: DiscoverBrowseQuery) => void
}) => {
  const genres = useDiscoverGenres(type)
  const genrePictures = useGenrePictures(type)
  const languages = useDiscoverLanguages()
  const ratings = useDiscoverRatings(type)
  const countries = useDiscoverCountries()
  const home = viewerRegion()
  const [draft, setDraft] = useState(query)
  const country = draft.watch_region ?? home
  const services = useDiscoverStreamingServices(type, country)
  const [moreServices, setMoreServices] = useState(false)
  const set = (patch: Partial<DiscoverBrowseQuery>) => {
    const next = { ...draft, ...patch }
    for (const key of Object.keys(next) as (keyof DiscoverBrowseQuery)[]) {
      const value = next[key]
      if (value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) delete next[key]
    }
    setDraft(next)
  }
  const setRelease = ({ from, to, release }: ReleaseDates) => set({ from, to, release })
  const serviceButton = (s: { id: number; name: string; logo_url: string | null }) => {
    const on = draft.providers?.includes(s.id) ?? false
    return (
      <button key={s.id} type="button" title={s.name} aria-label={s.name} aria-pressed={on}
        onClick={() => set({ providers: on ? draft.providers?.filter((p) => p !== s.id) : [...(draft.providers ?? []), s.id].slice(0, 20) })}
        className={cn('overflow-hidden rounded-lg ring-2 transition-opacity focus-visible:outline-none focus-visible:ring-ring', on ? 'ring-primary' : 'ring-transparent opacity-60 hover:opacity-100')}>
        {s.logo_url ? <img src={s.logo_url} alt="" className="aspect-square w-full object-cover" /> : <span className="flex aspect-square items-center justify-center bg-muted p-1 text-[10px] leading-tight">{s.name}</span>}
      </button>
    )
  }

  const loading = <p className="text-sm text-muted-foreground">Loading…</p>
  const sort = draft.sort ?? 'popularity-desc'
  const sorts = browseSorts(type)
  const picks = { shown: [...(draft.genres ?? []), ...(draft.anime === 'only' ? [ANIME.id] : [])], hidden: [...(draft.exclude_genres ?? []), ...(draft.anime === 'hide' ? [ANIME.id] : [])] }
  const setGenres = (shown: readonly number[], hidden: readonly number[]) => set({
    genres: shown.filter((id) => id !== ANIME.id), exclude_genres: hidden.filter((id) => id !== ANIME.id),
    anime: shown.includes(ANIME.id) ? 'only' : hidden.includes(ANIME.id) ? 'hide' : undefined,
  })
  const decades = releaseDecades()
  const decadeOn = decadesOn(draft, decades)
  const score = describeRange(draft.score_min, draft.score_max)
  const keywords = [...(draft.keywords ?? []), ...(draft.exclude_keywords ?? [])]
  const counted = searching ? searchableFilters(draft) : draft
  const has = (...keys: (keyof DiscoverBrowseQuery)[]) => keys.some((key) => counted[key] !== undefined)

  const tabs: FilterTab[] = [
    {
      id: 'sort', label: 'Sort', icon: faArrowDownWideShort, on: !searching && sort !== 'popularity-desc', summary: searching ? 'Closest match first' : sorts.find((s) => s.id === sort)?.label,
      content: <BrowsingOnly searching={searching}><SortChoices sorts={sorts} value={sort} onChange={(id) => set({ sort: id === 'popularity-desc' ? undefined : id })} /></BrowsingOnly>,
    },
    {
      id: 'genres', label: 'Genres', icon: faMasksTheater, on: has('genres', 'exclude_genres', 'anime'), summary: inWords(describeGenres(picks), draft.genre_match && picks.shown.length > 1 ? 'must have all' : ''),
      content: <>
        <FilterSection title="Match">
          <div role="group" aria-label="Match" className="flex flex-wrap gap-2">
            <FilterToggle on={!draft.genre_match} onClick={() => set({ genre_match: undefined })}>Any</FilterToggle>
            <FilterToggle on={draft.genre_match === 'all'} onClick={() => set({ genre_match: 'all' })}>All</FilterToggle>
          </div>
          <p className="text-xs text-muted-foreground">
            {draft.genre_match ? 'Titles have every genre you show.' : 'Titles have at least one of the genres you show.'}
            {!draft.genre_match && draft.anime === 'only' && draft.genres ? ' Anime always counts: only anime with one of the others is shown.' : ''}
          </p>
        </FilterSection>
        <FilterSection title="Genres">
          {genres ? <GenreCards genres={withAnime(genres)} pictures={genrePictures} picks={picks} max={20} onChange={({ shown, hidden }) => setGenres(shown, hidden)} /> : loading}
        </FilterSection>
      </>,
    },
    {
      id: 'release', label: 'Release', icon: faCalendarDays, on: has('release', 'from', 'to', 'status'),
      summary: inWords(RELEASE_STATUSES.find((s) => s.id === draft.release)?.label ?? '', describeDates(draft), describePicks(counted.status, 'show statuses', (id) => TV_STATUSES[id])),
      content: <>
        <FilterSection title="Status">
          <div className="flex flex-wrap gap-2">
            <FilterToggle on={!draft.release} onClick={() => setRelease(pickRelease(draft, undefined))}>Any</FilterToggle>
            {RELEASE_STATUSES.map((s) => <FilterToggle key={s.id} on={draft.release === s.id} onClick={() => setRelease(pickRelease(draft, s.id))}>{s.label}</FilterToggle>)}
          </div>
        </FilterSection>
        <FilterSection title="Decades">
          <div className="flex flex-wrap gap-2">
            {decades.map((d, i) => <FilterToggle key={d.label} on={decadeOn[i]} onClick={() => setRelease(pickDecade(draft, decades, i))}>{d.label}</FilterToggle>)}
          </div>
        </FilterSection>
        <FilterSection title={type === 'tv' ? 'First Air Date' : 'Release Date'}>
          <div className="grid grid-cols-2 gap-3">
            {(['from', 'to'] as const).map((end) => (
              <div key={end} className="min-w-0 space-y-1">
                <Label htmlFor={`filter-${end}`} className="text-xs text-muted-foreground">{end === 'from' ? 'From' : 'To'}</Label>
                <Input id={`filter-${end}`} type="date" value={draft[end] ?? ''} onChange={(e) => set({ [end]: e.target.value })} />
              </div>
            ))}
          </div>
        </FilterSection>
        {type === 'tv' ? (
          <BrowsingOnly searching={searching}><FilterSection title="Show Status">
            <FilterCheckList idPrefix="status" options={TV_STATUSES.map((name, id) => ({ id, name }))} chosen={draft.status ?? []} onChange={(ids) => set({ status: ids })} />
          </FilterSection></BrowsingOnly>
        ) : null}
      </>,
    },
    {
      id: 'ratings', label: 'Ratings', icon: faStar, on: has('rating', 'score_min', 'score_max', 'votes_min', 'votes_max'),
      summary: inWords(describePicks(counted.rating, 'ratings', (code) => code), score && `Score ${score.toLowerCase()}`, describeRange(draft.votes_min, draft.votes_max, ' votes')),
      content: <>
        <BrowsingOnly searching={searching}><FilterSection title="Content Rating">
          {ratings ? (
            <div className="flex flex-wrap gap-2">
              {ratings.map((r) => {
                const on = draft.rating?.includes(r.code) ?? false
                return <FilterToggle key={r.code} on={on} onClick={() => set({ rating: on ? draft.rating?.filter((c) => c !== r.code) : [...(draft.rating ?? []), r.code] })}>{r.code}</FilterToggle>
              })}
            </div>
          ) : loading}
        </FilterSection></BrowsingOnly>
        <FilterSection title="TMDB User Score">
          <RangeFilter labels={['Lowest TMDB user score', 'Highest TMDB user score']} unit="out of 10" min={1} max={10} step={0.5} low={draft.score_min} high={draft.score_max}
            describe={(low, high) => `Ratings between ${low} and ${high}`} onChange={(low, high) => set({ score_min: low, score_max: high })} />
        </FilterSection>
        <FilterSection title="TMDB User Vote Count">
          <RangeFilter labels={['Fewest TMDB user votes', 'Most TMDB user votes']} unit="votes" open min={0} max={1000} step={10} low={draft.votes_min} high={draft.votes_max}
            describe={(low, high) => `Number of votes between ${low} and ${high}`} onChange={(low, high) => set({ votes_min: low, votes_max: high })} />
        </FilterSection>
      </>,
    },
    {
      id: 'details', label: 'Details', icon: faCircleInfo, on: has('runtime_min', 'runtime_max', 'language', 'studio'),
      summary: inWords(describeRange(counted.runtime_min, counted.runtime_max, ' min'), describePicks(draft.language, 'languages', languageName), counted.studio ? '1 studio' : ''),
      content: <>
        <FilterSection title="Original Language">
          <LanguagePicker languages={languages} chosen={draft.language ?? []} onChange={(codes) => set({ language: codes })} />
        </FilterSection>
        <BrowsingOnly searching={searching}>
        <FilterSection title="Runtime">
          <RangeFilter labels={['Shortest runtime', 'Longest runtime']} unit="minutes" open min={0} max={400} step={5} low={draft.runtime_min} high={draft.runtime_max}
            describe={(low, high) => `${low}-${high} minute runtime`} onChange={(low, high) => set({ runtime_min: low, runtime_max: high })} />
        </FilterSection>
        {type === 'movie' ? (
          <FilterSection title="Studio">
            <FindFilter kind="companies" label="Studios" single chosen={draft.studio ? [draft.studio] : []} onChange={(ids) => set({ studio: ids[0] })} />
          </FilterSection>
        ) : null}
        </BrowsingOnly>
      </>,
    },
    {
      id: 'keywords', label: 'Keywords', icon: faTags, on: has('keywords', 'exclude_keywords'), summary: searching ? '' : describePicks(keywords, 'keywords'),
      content: <BrowsingOnly searching={searching}>
        <FilterSection title="Keywords">
          <FindFilter kind="keywords" label="Keywords" chosen={draft.keywords ?? []} onChange={(ids) => set({ keywords: ids })} />
        </FilterSection>
        <FilterSection title="Exclude Keywords">
          <FindFilter kind="keywords" label="Keywords to exclude" chosen={draft.exclude_keywords ?? []} onChange={(ids) => set({ exclude_keywords: ids })} />
        </FilterSection>
      </BrowsingOnly>,
    },
    {
      id: 'streaming', label: 'Streaming', icon: faTv, on: has('providers'), summary: describePicks(counted.providers, 'services'),
      content: (
        <BrowsingOnly searching={searching}><FilterSection title="Streaming Services">
          {/* Another country's services replace the ones picked. */}
          <Select value={country} onValueChange={(code) => { setMoreServices(false); set({ watch_region: code === home ? undefined : code, providers: undefined }) }}>
            <SelectTrigger className="w-full" aria-label="Streaming country"><SelectValue /></SelectTrigger>
            <SelectContent>
              {(countries?.some((c) => c.code === country) ? countries : [{ code: country, name: country }, ...(countries ?? [])]).map((c) => (
                <SelectItem key={c.code} value={c.code}>{c.name}</SelectItem>
              ))}
            </SelectContent>
          </Select>
          {services ? (
            <>
              <div className="grid grid-cols-5 gap-2 p-0.5 lg:grid-cols-8">
                {(moreServices ? services : services.slice(0, SERVICES_SHOWN)).map(serviceButton)}
              </div>
              {services.length > SERVICES_SHOWN ? (
                <button type="button" aria-expanded={moreServices} onClick={() => setMoreServices(!moreServices)}
                  className="flex w-full items-center gap-2 rounded-md py-1 text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50">
                  <span className="h-px flex-1 bg-border" aria-hidden="true" />
                  <FontAwesomeIcon icon={moreServices ? faArrowUp : faArrowDown} className="size-3" />
                  {moreServices ? 'Show Less' : 'Show More'}
                  <FontAwesomeIcon icon={moreServices ? faArrowUp : faArrowDown} className="size-3" />
                  <span className="h-px flex-1 bg-border" aria-hidden="true" />
                </button>
              ) : null}
            </>
          ) : loading}
        </FilterSection></BrowsingOnly>
      ),
    },
  ]

  return (
    <FiltersDialog open={open} onOpenChange={onOpenChange} tabs={tabs} active={countActiveFilters(counted)}
      onClear={() => setDraft(searching ? withoutSearchableFilters(draft) : { q: draft.q, exact: draft.exact, sort: draft.sort })} onApply={() => onApply({ ...draft, ...tidyRelease(draft) })} />
  )
}
