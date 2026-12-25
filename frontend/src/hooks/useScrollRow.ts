import { useCallback } from 'react'
import { centredScroll, scrollEdges } from '../lib/scrollEdges'

/** Fades the sides of a row that have more past them; goes with useScrollRow. */
export const scrollRowFade = 'data-[more=end]:mask-r-from-[calc(100%-3rem)] data-[more=start]:mask-l-from-[calc(100%-3rem)] data-[more=both]:mask-x-from-[calc(100%-3rem)]'

/**
 * For a row of tabs that scrolls sideways where it doesn't fit: keeps the open
 * one in view and marks the sides with more past them. `open` finds the open
 * one, by the attribute that says so. Returns the row's ref.
 */
export function useScrollRow(open: '[data-state=active]' | '[aria-current=true]') {
  return useCallback((row: HTMLElement | null) => {
    if (!row) return
    const showEdges = () => { row.dataset.more = scrollEdges(row) }
    const showOpen = () => {
      const item = row.querySelector<HTMLElement>(open)
      if (item) {
        const offset = item.getBoundingClientRect().left - row.getBoundingClientRect().left + row.scrollLeft
        const left = centredScroll(row, { offset, width: item.offsetWidth })
        if (left !== null) row.scrollLeft = left
      }
      showEdges()
    }
    showOpen()
    // Items can be added, opened or widened (by a count) after the first render.
    const changes = new MutationObserver(showOpen)
    changes.observe(row, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['data-state', 'aria-current'] })
    const sizes = new ResizeObserver(showOpen)
    sizes.observe(row)
    row.addEventListener('scroll', showEdges, { passive: true })
    return () => {
      changes.disconnect()
      sizes.disconnect()
      row.removeEventListener('scroll', showEdges)
    }
  }, [open])
}
