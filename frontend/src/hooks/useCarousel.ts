import { useCallback, useEffect, useRef, useState } from 'react'
import { scrollEdges, steppedScroll, type ScrollEdges } from '../lib/scrollEdges'

/**
 * For a row that scrolls sideways with buttons at its heading: says which sides
 * have more past them and moves the row most of its width at a time. Pass what
 * the row holds, so the sides are measured again when it changes.
 */
export function useCarousel(content: unknown) {
  const row = useRef<HTMLDivElement>(null)
  const [edges, setEdges] = useState<ScrollEdges>('none')
  const measure = useCallback(() => { if (row.current) setEdges(scrollEdges(row.current)) }, [])
  useEffect(() => {
    measure()
    window.addEventListener('resize', measure)
    return () => window.removeEventListener('resize', measure)
  }, [measure, content])
  const scroll = (direction: -1 | 1) => row.current?.scrollTo({ left: steppedScroll(row.current, direction) })
  return { row, edges, measure, scroll }
}
