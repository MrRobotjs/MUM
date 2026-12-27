import { useLayoutEffect, type RefObject } from 'react'

const GAP = 12

/**
 * Keeps toasts just above an element while it shows, so they never cover its
 * buttons. The Toaster reads --toast-bottom; without it toasts sit in the corner.
 */
export function useToastsAbove(active: boolean, element: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const target = element.current
    if (!active || !target) return
    const root = document.documentElement
    const place = () => root.style.setProperty('--toast-bottom', `${Math.round(window.innerHeight - target.getBoundingClientRect().top) + GAP}px`)
    place()
    // The element moves when the page scrolls or its content grows.
    const sizes = new ResizeObserver(place)
    sizes.observe(target)
    sizes.observe(document.body)
    const content = target.closest('form, main')
    if (content) sizes.observe(content)
    window.addEventListener('scroll', place, { capture: true, passive: true })
    window.addEventListener('resize', place)
    return () => {
      sizes.disconnect()
      window.removeEventListener('scroll', place, { capture: true })
      window.removeEventListener('resize', place)
      root.style.removeProperty('--toast-bottom')
    }
  }, [active, element])
}
