import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDown, faArrowUp, faChevronDown, faCircleXmark, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useDiscoverCountries, useDiscoverFind, useDiscoverGenres, useDiscoverLanguages, useDiscoverRatings, useDiscoverStreamingServices } from '../../hooks/useDiscover'
import { countActiveFilters, viewerRegion, type DiscoverBrowseQuery, type DiscoverChoice, type DiscoverLanguage, type DiscoverMediaType } from '../../lib/discover'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { RangeSlider } from '@/components/ui/slider'
import { cn } from '@/lib/utils'

const TV_STATUSES = ['Returning Series', 'Planned', 'In Production', 'Ended', 'Cancelled', 'Pilot']
// Streaming services past this many wait behind Show More.
const SERVICES_SHOWN = 24

const Section = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className="space-y-2">
    <h3 className="text-sm font-semibold">{title}</h3>
    {children}
  </section>
)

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
 * A date typed or picked is applied once the field is left or Enter is
 * pressed, so a half-typed year never reaches the address.
 */
const DateFilter = ({ id, label, value, min, max, onChange }: { id: string; label: string; value?: string; min?: string; max?: string; onChange: (date?: string) => void }) => {
  const [draft, setDraft] = useState(value ?? '')
  // A new date from the address (Clear, Back) replaces what was typed.
  const [shown, setShown] = useState(value)
  if (shown !== value) {
    setShown(value)
    setDraft(value ?? '')
  }
  const commit = (input: HTMLInputElement) => {
    // A half-typed date reads as empty; it is left alone until it is whole.
    if (input.validity.badInput || draft === (value ?? '')) return
    // A To date before From (or From after To) is not kept: the field goes back.
    if (input.validity.rangeUnderflow || input.validity.rangeOverflow) setDraft(value ?? '')
    else onChange(draft || undefined)
  }
  return (
    <div className="space-y-1">
      <Label htmlFor={id} className="text-xs text-muted-foreground">{label}</Label>
      <Input id={id} type="date" value={draft} min={min} max={max} onChange={(e) => setDraft(e.target.value)}
        onBlur={(e) => commit(e.currentTarget)} onKeyDown={(e) => { if (e.key === 'Enter') commit(e.currentTarget) }} />
    </div>
  )
}

/** A picked choice with a button to take it off. */
const Chip = ({ label, onRemove }: { label: string; onRemove: () => void }) => (
  <Badge variant="secondary" className="gap-1 pr-1">
    {label}
    <button type="button" aria-label={`Remove ${label}`} className="rounded-sm p-0.5 hover:bg-muted" onClick={onRemove}>
      <FontAwesomeIcon icon={faXmark} className="size-3" />
    </button>
  </Badge>
)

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
          {chosen.map((code) => <Chip key={code} label={name(code)} onRemove={() => onChange(chosen.filter((c) => c !== code))} />)}
          <input ref={input} role="combobox" aria-label="Original language" aria-expanded={open} aria-controls={listId} aria-autocomplete="list"
            aria-activedescendant={open && options[active] ? `${listId}-${options[active].code}` : undefined}
            value={text} maxLength={60} placeholder={chosen.length ? '' : 'Any language'}
            className="min-w-24 flex-1 bg-transparent py-0.5 text-sm outline-none placeholder:text-muted-foreground"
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

/** Search TMDB for studios or keywords and pick from what it finds. */
const FindFilter = ({ kind, label, chosen, single, onChange }: { kind: 'companies' | 'keywords'; label: string; chosen: number[]; single?: boolean; onChange: (ids: number[]) => void }) => {
  const [text, setText] = useState('')
  const [names, setNames] = useState<Record<number, string>>({})
  const { found, searching, error } = useDiscoverFind(kind, text)
  const pick = (choice: DiscoverChoice) => {
    setNames((n) => ({ ...n, [choice.id]: choice.name }))
    onChange(single ? [choice.id] : [...new Set([...chosen, choice.id])].slice(0, 20))
    setText('')
  }
  return (
    <div className="space-y-2">
      {chosen.length ? (
        <div className="flex flex-wrap gap-1.5">
          {chosen.map((id) => (
            <Chip key={id} label={names[id] ?? `${kind === 'companies' ? 'Studio' : 'Keyword'} ${id}`} onRemove={() => onChange(chosen.filter((c) => c !== id))} />
          ))}
        </div>
      ) : null}
      <Input value={text} onChange={(e) => setText(e.target.value)} placeholder={`Search ${label.toLowerCase()}`} aria-label={`Search ${label.toLowerCase()}`} maxLength={100} />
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

/** Checkboxes for a list of choices. */
const CheckList = ({ options, chosen, onChange, idPrefix }: { options: { id: number; name: string }[]; chosen: number[]; onChange: (ids: number[]) => void; idPrefix: string }) => (
  <div className="grid grid-cols-2 gap-x-3 gap-y-2">
    {options.map((o) => (
      <div key={o.id} className="flex items-center gap-2">
        <Checkbox id={`${idPrefix}-${o.id}`} checked={chosen.includes(o.id)}
          onCheckedChange={(on) => onChange(on ? [...chosen, o.id] : chosen.filter((c) => c !== o.id))} />
        <Label htmlFor={`${idPrefix}-${o.id}`} className="cursor-pointer text-sm font-normal">{o.name}</Label>
      </div>
    ))}
  </div>
)

/**
 * The Movies and TV Shows filter panel. Every change is written straight to
 * the page's address, so the grid starts again from the first page.
 */
export const DiscoverFilters = ({ type, query, open, onOpenChange, onChange }: {
  type: DiscoverMediaType; query: DiscoverBrowseQuery; open: boolean; onOpenChange: (open: boolean) => void; onChange: (next: DiscoverBrowseQuery) => void
}) => {
  const genres = useDiscoverGenres(type)
  const languages = useDiscoverLanguages()
  const ratings = useDiscoverRatings(type)
  const countries = useDiscoverCountries()
  const home = viewerRegion()
  const country = query.watch_region ?? home
  const services = useDiscoverStreamingServices(type, country)
  const [moreServices, setMoreServices] = useState(false)
  const set = (patch: Partial<DiscoverBrowseQuery>) => {
    const next = { ...query, ...patch }
    for (const key of Object.keys(next) as (keyof DiscoverBrowseQuery)[]) {
      const value = next[key]
      if (value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) delete next[key]
    }
    onChange(next)
  }
  const active = countActiveFilters(query)
  const serviceButton = (s: { id: number; name: string; logo_url: string | null }) => {
    const on = query.providers?.includes(s.id) ?? false
    return (
      <button key={s.id} type="button" title={s.name} aria-label={s.name} aria-pressed={on}
        onClick={() => set({ providers: on ? query.providers?.filter((p) => p !== s.id) : [...(query.providers ?? []), s.id].slice(0, 20) })}
        className={cn('overflow-hidden rounded-lg ring-2 transition-opacity focus-visible:outline-none focus-visible:ring-ring', on ? 'ring-primary' : 'ring-transparent opacity-60 hover:opacity-100')}>
        {s.logo_url ? <img src={s.logo_url} alt="" className="aspect-square w-full object-cover" /> : <span className="flex aspect-square items-center justify-center bg-muted p-1 text-[10px] leading-tight">{s.name}</span>}
      </button>
    )
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 overflow-y-auto sm:max-w-md"
        // Escape in an open language list closes the list, not the panel.
        onEscapeKeyDown={(e) => { if (e.target instanceof Element && e.target.matches('[role="combobox"][aria-expanded="true"]')) e.preventDefault() }}>
        <SheetHeader>
          <SheetTitle>Filters</SheetTitle>
          <SheetDescription>{active === 1 ? '1 Active Filter' : `${active} Active Filters`}</SheetDescription>
        </SheetHeader>
        <div className="space-y-6 px-4 pb-6">
          <Section title={type === 'tv' ? 'First Air Date' : 'Release Date'}>
            <div className="grid grid-cols-2 gap-3">
              <DateFilter id="filter-from" label="From" value={query.from} max={query.to} onChange={(from) => set({ from })} />
              <DateFilter id="filter-to" label="To" value={query.to} min={query.from} onChange={(to) => set({ to })} />
            </div>
          </Section>
          {type === 'movie' ? (
            <Section title="Studio">
              <FindFilter kind="companies" label="Studios" single chosen={query.studio ? [query.studio] : []} onChange={(ids) => set({ studio: ids[0] })} />
            </Section>
          ) : null}
          <Section title="Genres">
            {genres ? <CheckList idPrefix="genre" options={genres} chosen={query.genres ?? []} onChange={(ids) => set({ genres: ids })} />
              : <p className="text-sm text-muted-foreground">Loading…</p>}
          </Section>
          {type === 'tv' ? (
            <Section title="Status">
              <CheckList idPrefix="status" options={TV_STATUSES.map((name, id) => ({ id, name }))} chosen={query.status ?? []} onChange={(ids) => set({ status: ids })} />
            </Section>
          ) : null}
          <Section title="Keywords">
            <FindFilter kind="keywords" label="Keywords" chosen={query.keywords ?? []} onChange={(ids) => set({ keywords: ids })} />
          </Section>
          <Section title="Exclude Keywords">
            <FindFilter kind="keywords" label="Keywords to exclude" chosen={query.exclude_keywords ?? []} onChange={(ids) => set({ exclude_keywords: ids })} />
          </Section>
          <Section title="Original Language">
            <LanguagePicker languages={languages} chosen={query.language ?? []} onChange={(codes) => set({ language: codes })} />
          </Section>
          <Section title="Content Rating">
            {ratings ? (
              <div className="flex flex-wrap gap-2">
                {ratings.map((r) => {
                  const on = query.rating?.includes(r.code) ?? false
                  return (
                    <Button key={r.code} type="button" size="sm" variant={on ? 'default' : 'outline'} className="rounded-full" aria-pressed={on}
                      onClick={() => set({ rating: on ? query.rating?.filter((c) => c !== r.code) : [...(query.rating ?? []), r.code] })}>{r.code}</Button>
                  )
                })}
              </div>
            ) : <p className="text-sm text-muted-foreground">Loading…</p>}
          </Section>
          <Section title="Runtime">
            <RangeFilter labels={['Shortest runtime', 'Longest runtime']} unit="minutes" open min={0} max={400} step={5} low={query.runtime_min} high={query.runtime_max}
              describe={(low, high) => `${low}-${high} minute runtime`} onChange={(low, high) => set({ runtime_min: low, runtime_max: high })} />
          </Section>
          <Section title="TMDB User Score">
            <RangeFilter labels={['Lowest TMDB user score', 'Highest TMDB user score']} unit="out of 10" min={1} max={10} step={0.5} low={query.score_min} high={query.score_max}
              describe={(low, high) => `Ratings between ${low} and ${high}`} onChange={(low, high) => set({ score_min: low, score_max: high })} />
          </Section>
          <Section title="TMDB User Vote Count">
            <RangeFilter labels={['Fewest TMDB user votes', 'Most TMDB user votes']} unit="votes" open min={0} max={1000} step={10} low={query.votes_min} high={query.votes_max}
              describe={(low, high) => `Number of votes between ${low} and ${high}`} onChange={(low, high) => set({ votes_min: low, votes_max: high })} />
          </Section>
          <Section title="Streaming Services">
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
                <div className="grid grid-cols-5 gap-2">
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
            ) : <p className="text-sm text-muted-foreground">Loading…</p>}
          </Section>
          {active ? (
            <Button variant="outline" className="w-full" onClick={() => onChange(query.sort ? { sort: query.sort } : {})}>
              <FontAwesomeIcon icon={faCircleXmark} />Clear Active Filters
            </Button>
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  )
}
