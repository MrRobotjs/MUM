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

/**
 * Where a button moves a row to, most of its width at a time. It is a place
 * inside the row however often the button is pressed: iPhones follow a scroll
 * past the first or last item and can stay there.
 */
export const steppedScroll = ({ scrollLeft, clientWidth, scrollWidth }: Pick<Element, 'scrollLeft' | 'clientWidth' | 'scrollWidth'>, direction: -1 | 1): number =>
  Math.min(Math.max(scrollLeft + direction * clientWidth * 0.8, 0), Math.max(scrollWidth - clientWidth, 0))
