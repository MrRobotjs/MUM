import { useEffect, useEffectEvent, useId, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { searchText } from '../../lib/discover'
import { appPaths } from '../../router/appLinks'
import { useSearchPlace } from './DiscoverLink'
import { SearchExamples } from './SearchExamples'
import { Spinner } from '@/components/ui/spinner'
import { SearchInput } from '@/components/common/SearchInput'

type DiscoverSearchFieldProps = {
  value: string
  onChange: (next: string) => void
  onSubmit: () => void
  autoFocus?: boolean
  label?: string
  size?: 'default' | 'lg'
  /** Searches to offer while the box is used and still empty. On a phone they're as wide as the positioned element around the box. */
  examples?: readonly string[]
}

/** Discover's search box: for everything on Discover unless the label says otherwise. */
export const DiscoverSearchField = ({ value, onChange, onSubmit, autoFocus, label = 'Search Discover', size = 'lg', examples }: DiscoverSearchFieldProps) => {
  const [active, setActive] = useState(false)
  const hint = useId()
  const showExamples = Boolean(examples && active && !value)
  return (
    <form role="search" onSubmit={(e) => { e.preventDefault(); onSubmit() }} className="w-full md:relative"
      onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setActive(false) }}
      onKeyDown={(e) => { if (e.key === 'Escape') setActive(false) }}>
      <SearchInput size={size} placeholder={label} aria-label={label} value={value} autoFocus={autoFocus} aria-describedby={showExamples ? hint : undefined}
        onFocus={() => setActive(true)} onClick={() => setActive(true)} onChange={(next) => { setActive(true); onChange(next) }} />
      {examples && showExamples ? (
        <SearchExamples id={hint} examples={examples} onPick={(example) => {
          onChange(example)
          // Puts a phone's keyboard away, so the results can be seen.
          if (document.activeElement instanceof HTMLElement) document.activeElement.blur()
        }} />
      ) : null}
    </form>
  )
}

/** Says that a music search is still going on, and how often MusicBrainz was asked again. */
export const SearchProgress = ({ retries }: { retries: number }) => (
  <div className="text-center">
    <p role="status" className="flex items-center justify-center gap-2 text-sm"><Spinner className="size-4" />{retries ? 'Still searching…' : 'Searching…'}</p>
    {/* The line is kept free, so nothing moves when the counter appears. */}
    <p className="mt-1 min-h-4 text-xs text-muted-foreground tabular-nums">{retries ? `Retry ${retries}` : null}</p>
  </div>
)

const PLACES = {
  movie: { to: appPaths.discoverMovies, label: 'Search movies' },
  tv: { to: appPaths.discoverTvShows, label: 'Search TV shows' },
} as const

/**
 * The search box above a title or collection page: typing carries on the
 * search on Movies, TV Shows or Discover, whichever the visit started on, so
 * you can keep looking without going back first.
 */
export const DiscoverSearchBar = () => {
  const searchIn = useSearchPlace()
  const place = searchIn ? PLACES[searchIn] : null
  const [input, setInput] = useState('')
  const navigate = useNavigate()
  const go = (text: string) => {
    const q = searchText(text)
    if (q) void navigate({ to: place?.to ?? appPaths.discover, search: { q }, state: { searching: true } })
  }
  const goLater = useEffectEvent(go)
  useEffect(() => {
    if (!searchText(input)) return
    const timer = window.setTimeout(() => goLater(input), 600)
    return () => window.clearTimeout(timer)
  }, [input])
  return <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => go(input)} label={place?.label} />
}
