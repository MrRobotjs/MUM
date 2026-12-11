import {getServiceMeta} from '../config/mediaServiceMetadata';
import type {AccountLeftover, ProfileServiceAccount} from './serviceAccounts';

// One side of a move: a MUM account and the server accounts it owns.
export type MoveSide = Readonly<{uuid: string; name: string; accounts: readonly ProfileServiceAccount[]}>;
// A server account moving from one MUM account to another, before it is confirmed.
export type MoveDraft = Readonly<{from: MoveSide; to: MoveSide; service: string}>;

export function startMove(from: MoveSide, to: MoveSide, service: string): MoveDraft {
  if (from.uuid === to.uuid) throw Error('Choose two different MUM accounts.');
  if (!from.accounts.some(account => account.uuid === service)) throw Error('That server account does not belong to the From account.');
  return {from, to, service};
}

// The other direction: the sides swap and one of the new From side's accounts
// moves. Null when that side has nothing to move.
export function reverseMove(draft: MoveDraft): MoveDraft | null {
  const first = draft.to.accounts[0];
  return first ? startMove(draft.to, draft.from, first.uuid) : null;
}

export const pickMoving = (draft: MoveDraft, service: string): MoveDraft => startMove(draft.from, draft.to, service);

export const movingAccount = (draft: MoveDraft): ProfileServiceAccount =>
  draft.from.accounts.find(account => account.uuid === draft.service)!;

export function moveSentence(draft: MoveDraft): string {
  const account = movingAccount(draft);
  return `${getServiceMeta(account.service_type).label} account “${account.external_username || 'Unnamed account'}” moves from MUM account ${draft.from.name} to MUM account ${draft.to.name}.`;
}

export const moveNotes = (draft: MoveDraft): string[] => [
  'Watch history recorded with this server account moves with it.',
  `Requests and issues stay with the MUM account ${draft.from.name}.`,
  `Signing in with this server account will sign in as ${draft.to.name} from now on.`,
  'Nothing on the media server itself changes.',
];

const counted = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

// The offer to delete the MUM account a move left with no server accounts,
// or null when there is nothing to offer. Deleting retires the account, so
// its requests and issues stay on record.
export function leftoverOffer(leftover: AccountLeftover): string | null {
  if (leftover.owned > 0 || !leftover.canDelete) return null;
  const offer = `${leftover.name} has no server accounts left. Delete that MUM account?`;
  if (leftover.requests === 0 && leftover.issues === 0) return offer;
  return `${offer} Its ${counted(leftover.requests, 'request', 'requests')} and ${counted(leftover.issues, 'issue', 'issues')} stay on record.`;
}
