import { useEffect, useEffectEvent, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { searchText } from '../../lib/discover'
import { appPaths } from '../../router/appLinks'
import { Spinner } from '@/components/ui/spinner'
import { SearchInput } from '@/components/common/SearchInput'

/** Discover's search box: for everything on Discover unless the label says otherwise. */
export const DiscoverSearchField = ({ value, onChange, onSubmit, autoFocus, label = 'Search Discover', size = 'lg' }: { value: string; onChange: (next: string) => void; onSubmit: () => void; autoFocus?: boolean; label?: string; size?: 'default' | 'lg' }) => (
  <form role="search" onSubmit={(e) => { e.preventDefault(); onSubmit() }} className="w-full">
    <SearchInput size={size} placeholder={label} aria-label={label} value={value} onChange={onChange} autoFocus={autoFocus} />
  </form>
)

/** Says that a music search is still going on, and how often MusicBrainz was asked again. */
export const SearchProgress = ({ retries }: { retries: number }) => (
  <div className="text-center">
    <p role="status" className="flex items-center justify-center gap-2 text-sm"><Spinner className="size-4" />{retries ? 'Still searching…' : 'Searching…'}</p>
    {/* The line is kept free, so nothing moves when the counter appears. */}
    <p className="mt-1 min-h-4 text-xs text-muted-foreground tabular-nums">{retries ? `Retry ${retries}` : null}</p>
  </div>
)

/**
 * The search box above a title or collection page: typing carries on the
 * search on Discover, so you can keep looking without going back first.
 */
export const DiscoverSearchBar = () => {
  const [input, setInput] = useState('')
  const navigate = useNavigate()
  const go = (text: string) => {
    const q = searchText(text)
    if (q) void navigate({ to: appPaths.discover, search: { q } })
  }
  const goLater = useEffectEvent(go)
  useEffect(() => {
    if (!searchText(input)) return
    const timer = window.setTimeout(() => goLater(input), 600)
    return () => window.clearTimeout(timer)
  }, [input])
  return <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => go(input)} />
}
