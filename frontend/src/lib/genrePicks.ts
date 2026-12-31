/** The genres to show and the ones to hide. */
export type GenrePicks<ID extends number | string> = { shown: readonly ID[]; hidden: readonly ID[] }

/** The next step for a genre: shown, then hidden, then neither. A full list is skipped. */
export function cycleGenre<ID extends number | string>({ shown, hidden }: GenrePicks<ID>, id: ID, max: number): GenrePicks<ID> {
  const without = (list: readonly ID[]) => list.filter((other) => other !== id)
  if (hidden.includes(id)) return { shown, hidden: without(hidden) }
  if (!shown.includes(id) && shown.length < max) return { shown: [...shown, id], hidden }
  return { shown: without(shown), hidden: hidden.length < max ? [...hidden, id] : hidden }
}

/** "2 shown, 1 hidden" for a filter tab; empty without any. */
export const describeGenres = <ID extends number | string>({ shown, hidden }: GenrePicks<ID>) =>
  [shown.length ? `${shown.length} shown` : '', hidden.length ? `${hidden.length} hidden` : ''].filter(Boolean).join(', ')
