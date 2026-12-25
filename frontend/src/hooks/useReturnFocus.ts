import { useCallback, useLayoutEffect, useRef } from 'react'

/**
 * Dialogs and drawers opened from state have no Radix trigger, so Radix has
 * nothing to give focus back to on close. This remembers what was focused
 * when one opened (before Radix moves focus inside it) and returns to it.
 * With `replace`, that runs on close instead.
 */
export const useReturnFocus = (open: boolean, replace?: (event: Event) => void) => {
  const returnTo = useRef<HTMLElement | null>(null)

  useLayoutEffect(() => {
    if (!open) return
    const active = document.activeElement
    returnTo.current = active instanceof HTMLElement && active !== document.body ? active : null
  }, [open])

  return useCallback((event: Event) => {
    const target = returnTo.current
    returnTo.current = null
    if (replace) {
      replace(event)
      return
    }
    if (target?.isConnected) {
      event.preventDefault()
      target.focus()
    }
  }, [replace])
}
