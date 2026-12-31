import { useEffect, useEffectEvent, useState } from 'react'
import { searchText } from '../lib/discover'

/**
 * A Discover search box whose search is kept in the address: what is typed is
 * searched once typing pauses, or at once with Enter, and Back and Forward
 * change the box. `search` gets nothing when the box is emptied.
 */
export function useDiscoverSearchInput(query: string | undefined, search: (query: string | undefined) => void, pauseMs: number) {
  const [value, setValue] = useState(query ?? '')
  const [seen, setSeen] = useState(query)
  if (seen !== query) {
    setSeen(query)
    if ((searchText(value) ?? undefined) !== query) setValue(query ?? '')
  }
  const run = (text: string) => {
    const next = searchText(text) ?? undefined
    if (next !== query) search(next)
  }
  const runLater = useEffectEvent(run)
  useEffect(() => {
    const timer = window.setTimeout(() => runLater(value), pauseMs)
    return () => window.clearTimeout(timer)
  }, [value, pauseMs])
  return { value, onChange: setValue, onSubmit: () => run(value) }
}
