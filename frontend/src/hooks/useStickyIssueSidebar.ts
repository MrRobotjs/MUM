import { useLayoutEffect, useRef } from 'react'
import { useMediaQuery } from '../store/mediaQueryStore'

const viewportInset = 24

type SidebarGeometry = {
  trackTop: number
  trackHeight: number
  sidebarHeight: number
  viewportHeight: number
}

export function issueSidebarOffset(previous: number, { trackTop, trackHeight, sidebarHeight, viewportHeight }: SidebarGeometry) {
  const top = viewportInset - trackTop
  const bottom = viewportHeight - viewportInset - sidebarHeight - trackTop
  // Keep the current offset until an edge reaches its inset. If the sidebar
  // fits, the top inset always wins.
  const offset = Math.min(top, Math.max(bottom, previous))
  return Math.max(0, Math.min(trackHeight - sidebarHeight, offset))
}

export function useStickyIssueSidebar(issueId: number) {
  const trackRef = useRef<HTMLDivElement>(null)
  const sidebarRef = useRef<HTMLElement>(null)
  const desktop = useMediaQuery('(min-width: 64rem)')

  useLayoutEffect(() => {
    const track = trackRef.current
    const sidebar = sidebarRef.current
    if (!desktop || !track || !sidebar) return

    let offset = 0
    let frame: number | undefined
    const update = () => {
      frame = undefined
      const bounds = track.getBoundingClientRect()
      const next = issueSidebarOffset(offset, {
        trackTop: bounds.top,
        trackHeight: bounds.height,
        sidebarHeight: sidebar.getBoundingClientRect().height,
        viewportHeight: document.documentElement.clientHeight,
      })
      if (next === offset) return
      offset = next
      sidebar.style.top = `${offset}px`
    }
    const schedule = () => {
      frame ??= window.requestAnimationFrame(update)
    }
    const observer = new ResizeObserver(schedule)
    observer.observe(track)
    observer.observe(sidebar)
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    update()

    return () => {
      observer.disconnect()
      window.removeEventListener('scroll', schedule)
      window.removeEventListener('resize', schedule)
      if (frame !== undefined) window.cancelAnimationFrame(frame)
      sidebar.style.removeProperty('top')
    }
  }, [desktop, issueId])

  return { trackRef, sidebarRef }
}
