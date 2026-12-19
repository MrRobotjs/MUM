// Before server accounts are deleted, MUM asks what happens to each person who
// would be left with none of them: keep their MUM account (with its history
// and notes) or delete it too. Edit Users and Purge both use this.

/** A server account about to be deleted, with the person who owns it. */
export type OwnedServerAccount = Readonly<{
  uuid: string;
  /** The MUM account that owns it, or null for none. */
  owner: string | null;
  ownerName: string;
  /** The owner's other server accounts still on their servers. */
  others: readonly string[];
  /** False when `others` may be cut short; such a person is never counted. */
  othersComplete: boolean;
}>;

export type PersonLosingAccess = Readonly<{ uuid: string; name: string }>;

/**
 * The people whose every server account is in `removing`, other than those
 * whose MUM accounts are being deleted anyway, each listed once.
 */
export function peopleLosingLastServerAccount(accounts: readonly OwnedServerAccount[], removing: ReadonlySet<string>, deletingPeople: ReadonlySet<string>): PersonLosingAccess[] {
  const out: PersonLosingAccess[] = [];
  const seen = new Set<string>();
  for (const account of accounts) {
    const owner = account.owner;
    if (!owner || seen.has(owner) || deletingPeople.has(owner) || !removing.has(account.uuid)) continue;
    seen.add(owner);
    const all = accounts.filter(each => each.owner === owner);
    if (all.some(each => !each.othersComplete || each.others.some(other => !removing.has(other)))) continue;
    out.push({ uuid: owner, name: account.ownerName });
  }
  return out;
}
