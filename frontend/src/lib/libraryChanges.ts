/** A library on one server's card: given to every selected account, to none, or to some of them. */
export type LibraryState = 'on' | 'off' | 'mixed';

export type ChangeLibrary = { id: string; externalId: string; name: string };

/** A library as the review shows it; count is set when it concerns only some of the accounts. */
export type LibraryChip = { name: string; tone: 'added' | 'removed' | 'kept'; count?: number };

export type LibraryPlan = {
  /** Server IDs of the libraries to give and to take away. */
  add: string[];
  remove: string[];
  chips: LibraryChip[];
  /** Libraries none of the accounts has, before or after. */
  notShared: number;
  /** Whether every account ends up with no library at all. */
  losesAll: boolean;
};

/** Each library's state from the libraries each selected account holds (library IDs per account). */
export function libraryStates(libraries: ChangeLibrary[], held: string[][]): Record<string, LibraryState> {
  const states: Record<string, LibraryState> = {};
  for (const library of libraries) {
    const holders = held.filter(ids => ids.includes(library.id)).length;
    states[library.id] = holders === 0 ? 'off' : holders === held.length ? 'on' : 'mixed';
  }
  return states;
}

/**
 * What a change to one server's libraries sends and how the review shows it.
 * Only libraries whose state changed are sent, as additions and removals, so
 * each account keeps the rest of its own libraries; a library left mixed is
 * not touched.
 */
export function libraryPlan(libraries: ChangeLibrary[], held: string[][], base: Record<string, LibraryState>, now: Record<string, LibraryState>): LibraryPlan {
  const plan: LibraryPlan = { add: [], remove: [], chips: [], notShared: 0, losesAll: false };
  const accounts = held.length;
  const some = (count: number) => (count < accounts ? { count } : {});
  for (const library of libraries) {
    const holders = held.filter(ids => ids.includes(library.id)).length;
    const state = now[library.id] ?? 'off';
    if (state !== (base[library.id] ?? 'off') && state === 'on') {
      plan.add.push(library.externalId);
      plan.chips.push({ name: library.name, tone: 'added', ...some(accounts - holders) });
    } else if (state !== (base[library.id] ?? 'off') && state === 'off') {
      plan.remove.push(library.externalId);
      plan.chips.push({ name: library.name, tone: 'removed', ...some(holders) });
    } else if (holders > 0) {
      plan.chips.push({ name: library.name, tone: 'kept', ...some(holders) });
    } else {
      plan.notShared++;
    }
  }
  const added = libraries.filter(library => plan.add.includes(library.externalId)).map(library => library.id);
  const removed = libraries.filter(library => plan.remove.includes(library.externalId)).map(library => library.id);
  plan.losesAll = accounts > 0 && held.every(ids => added.length === 0 && ids.every(id => removed.includes(id)));
  return plan;
}
