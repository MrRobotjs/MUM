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
 * The warning shown when someone tries to leave or close with unsaved
 * changes: it turns on for a few seconds and shakes the element that holds
 * the save controls. Each new attempt restarts it. The shake is a one-off
 * animation, so it never replays the element's own opening animation, and it
 * is skipped when reduced motion is preferred.
 */
export function useUnsavedWarning(dirty: boolean, target: RefObject<HTMLElement | null>) {
  const [warning, setWarning] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)

  const warn = () => {
    if (timer.current) clearTimeout(timer.current)
    setWarning(true)
    timer.current = setTimeout(() => setWarning(false), 2500)
    const element = target.current
    const reduced = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    if (element && typeof element.animate === 'function' && !reduced) {
      element.animate(shakeFrames, { duration: 400, easing: 'ease-in-out', composite: 'add' })
    }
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
