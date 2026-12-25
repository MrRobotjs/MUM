export type ScrollEdges = 'none' | 'start' | 'end' | 'both'

/** The sides of a sideways-scrolling row that have more past them; a pixel of rounding doesn't count. */
export const scrollEdges = ({ scrollLeft, clientWidth, scrollWidth }: Pick<Element, 'scrollLeft' | 'clientWidth' | 'scrollWidth'>): ScrollEdges => {
  const start = scrollLeft > 1
  const end = scrollLeft + clientWidth < scrollWidth - 1
  return start && end ? 'both' : start ? 'start' : end ? 'end' : 'none'
}

/** Where to scroll a row so one of its items sits in the middle, or null while everything fits. */
export const centredScroll = (row: { clientWidth: number; scrollWidth: number }, item: { offset: number; width: number }): number | null => {
  const furthest = row.scrollWidth - row.clientWidth
  if (furthest <= 1) return null
  return Math.min(Math.max(item.offset + item.width / 2 - row.clientWidth / 2, 0), furthest)
}
