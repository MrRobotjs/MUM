import { useEffect, useRef, useState, type RefObject } from 'react'

const shakeFrames: Keyframe[] = [
  { transform: 'translateX(0)' },
  { transform: 'translateX(-8px)' },
  { transform: 'translateX(8px)' },
  { transform: 'translateX(-5px)' },
  { transform: 'translateX(5px)' },
  { transform: 'translateX(0)' },
]

/**
 * Shakes an element once to draw the eye to a refused action. A one-off
 * animation, so it never replays the element's own opening animation; skipped
 * when reduced motion is preferred.
 */
export function shake(element: HTMLElement | null) {
  const reduced = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (element && typeof element.animate === 'function' && !reduced) {
    element.animate(shakeFrames, { duration: 400, easing: 'ease-in-out', composite: 'add' })
  }
}

/**
 * The warning shown when someone tries to leave or close with unsaved
 * changes: it turns on for a few seconds and shakes the element that holds
 * the save controls. Each new attempt restarts it.
 */
export function useUnsavedWarning(dirty: boolean, target: RefObject<HTMLElement | null>) {
  const [warning, setWarning] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)

  const warn = () => {
    if (timer.current) clearTimeout(timer.current)
    setWarning(true)
    timer.current = setTimeout(() => setWarning(false), 2500)
    shake(target.current)
  }

  useEffect(() => {
    if (!dirty) {
      if (timer.current) clearTimeout(timer.current)
      setWarning(false)
    }
  }, [dirty])
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])

  return { warning, warn }
}
