/**
 * The ticked users after a click. A click ticks or unticks one user; a
 * shift-click ticks everyone in `order` between `anchor` (the last clicked
 * user) and this one. Ticked users that aren't in `order`, such as those on
 * another page or outside the current search, stay ticked.
 */
export function nextUserSelection(selected: ReadonlySet<string>, id: string, order: readonly string[], anchor: string | null, shift: boolean): Set<string> {
  const next = new Set(selected);
  const from = shift && anchor ? order.indexOf(anchor) : -1;
  const to = order.indexOf(id);
  if (from >= 0 && to >= 0) {
    for (const each of order.slice(Math.min(from, to), Math.max(from, to) + 1)) next.add(each);
    return next;
  }
  if (next.has(id)) next.delete(id);
  else next.add(id);
  return next;
}
