import type {EditIntent} from './editOperations';

// One selected server account on the Edit Users "Linked accounts" tab and the
// MUM account that owns it now.
export type LinkRow = {
  uuid: string;
  displayName: string;
  serviceType: string | null;
  serverName: string | null;
  avatarUrl: string | null;
  owner: {uuid: string; name: string} | null;
};
// The MUM account chosen for each row, by row uuid; '' means nobody.
export type LinkChoices = Readonly<Record<string, string>>;

const chosen = (row: LinkRow, choices: LinkChoices) => choices[row.uuid] ?? row.owner?.uuid ?? '';
const changedRows = (rows: readonly LinkRow[], choices: LinkChoices) => rows.filter(row => chosen(row, choices) !== (row.owner?.uuid ?? ''));

export const linkChanged = (rows: readonly LinkRow[], choices: LinkChoices) => changedRows(rows, choices).length > 0;

// The edit requests for the changed rows: an account nobody owns is linked,
// one another MUM account owns is moved, and "nobody" unlinks it. Rows going
// to the same MUM account share one request.
export function linkEditRequests(rows: readonly LinkRow[], choices: LinkChoices, name: (uuid: string) => string): {label: string; ids: string[]; intent: EditIntent}[] {
  const links = new Map<string, string[]>(), moves = new Map<string, string[]>(), unlinks: string[] = [];
  for (const row of changedRows(rows, choices)) {
    const to = chosen(row, choices);
    if (!to) unlinks.push(row.uuid);
    else {
      const group = row.owner ? moves : links;
      group.set(to, [...group.get(to) ?? [], row.uuid]);
    }
  }
  return [
    ...[...links].map(([to, ids]) => ({label: `Link to ${name(to)}`, ids, intent: {action: 'link_local', target_local_user_uuid: to} as EditIntent})),
    ...[...moves].map(([to, ids]) => ({label: `Move to ${name(to)}`, ids, intent: {action: 'move_local', target_local_user_uuid: to} as EditIntent})),
    ...(unlinks.length ? [{label: 'Unlink accounts', ids: unlinks, intent: {action: 'unlink_local'} as EditIntent}] : []),
  ];
}

// One line listing every change with its direction.
export function linkSummary(rows: readonly LinkRow[], choices: LinkChoices, name: (uuid: string) => string): string {
  const changes = changedRows(rows, choices);
  if (!changes.length) return 'No changes yet.';
  const who = (uuid: string) => uuid ? name(uuid) : 'nobody';
  const lines = changes.map(row => `${row.displayName}: ${who(row.owner?.uuid ?? '')} → ${who(chosen(row, choices))}`);
  return `${changes.length} ${changes.length === 1 ? 'change' : 'changes'}: ${lines.join('; ')}. Nothing changes until you confirm on Review.`;
}
