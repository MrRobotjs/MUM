import {reasonLabels} from './editOperations';
import type {ReviewedEdit, ReviewedEditResult} from './reviewedEdits';

// The Edit Users review and results screens describe each account's outcome
// in plain words. Operation references and result codes stay behind
// Technical details.

export type ResultTone = 'done' | 'same' | 'warning' | 'failed' | 'skipped';
export type AccountResult = {word: string; tone: ResultTone; sentence: string | null};

const asSentence = (text: string) => `${text.charAt(0).toUpperCase()}${text.slice(1)}${/[.!?]$/.test(text) ? '' : '.'}`;

function skippedSentence(reason: string, where: string): string {
  switch (reason) {
    case 'protected_owner': return "This is the owner's account, which MUM never changes.";
    case 'protected_self': return 'This is your own account, which you cannot change here.';
    case 'administrator': return "This is an administrator's account, which cannot be changed here.";
    case 'protected_account': case 'ranks_above': return 'This belongs to the owner or to someone who ranks above you, so you cannot change it.';
    case 'service_only': case 'service_account_required': return 'MUM accounts do not have this setting; it is changed on their server accounts.';
    case 'setting_unsupported': return `${where} cannot change this setting.`;
    case 'setting_unknown': return `${where} did not report the current setting, so MUM left it alone.`;
    case 'pending_work': return `Another change is still running on ${where}. Try again once it is done.`;
    case 'server_unavailable': return `${where} could not be reached.`;
    case 'unsupported': return `${where} does not support this change.`;
    case 'provider_inspection_failed': return `${where} could not be read, so nothing was sent.`;
    default: return asSentence(`Skipped: ${reasonLabels[reason] ?? reason.replace(/_/g, ' ').toLowerCase()}`);
  }
}

function failedSentence(reason: string, where: string): string {
  switch (reason) {
    case 'REMOTE_NOT_APPLIED': return `${where} still shows the old setting, so nothing changed. You can try again.`;
    case 'provider_rejected': case 'PROVIDER_REJECTED': return `${where} refused the change. Nothing was changed for this account.`;
    default: return `${where} did not make the change. Nothing was changed for this account.`;
  }
}

function unknownSentence(reason: string, where: string): string {
  switch (reason) {
    case 'PLEX_SHARE_LOST': return `Plex removed their share of ${where}. Check their access in Plex.`;
    case 'REMOTE_POLICY_CHANGED': return `Something else on the account changed on ${where} at the same time, so MUM cannot confirm the result. Check it on the server.`;
    default: return `${where} didn't confirm the change, so MUM can't tell yet whether it went through. MUM won't send it again on its own.`;
  }
}

/** One account's outcome as the results show it. where names its server. */
export function accountResult(outcome: string, reason: string, where: string): AccountResult {
  const server = where || 'The server';
  switch (outcome) {
    case 'updated': return {word: 'Changed', tone: 'done', sentence: null};
    case 'deleted': return {word: 'Deleted', tone: 'done', sentence: null};
    case 'unchanged': return {word: 'Already set', tone: 'same', sentence: null};
    case 'unknown': return {word: 'Not confirmed', tone: 'warning', sentence: unknownSentence(reason, server)};
    case 'failed': return {word: 'Not changed', tone: 'failed', sentence: failedSentence(reason, server)};
    case 'skipped': return reason === 'ignored_unconfirmed'
      ? {word: 'Ignored', tone: 'skipped', sentence: 'Review ended without confirming the server result. Sync can resume.'}
      : {word: 'Skipped', tone: 'skipped', sentence: skippedSentence(reason, server)};
    case 'pending': return {word: 'Not started', tone: 'skipped', sentence: 'This change was not sent.'};
    default: return {word: asSentence(outcome.replace(/_/g, ' ')).replace(/\.$/, ''), tone: 'skipped', sentence: null};
  }
}

/**
 * One result line per account. An account still waiting when the request was
 * cut off may or may not have changed, so it reads as not confirmed.
 */
export function resultRows(result: ReviewedEditResult, where: string | ((uuid: string) => string)): {uuid: string; result: AccountResult}[] {
  return (result.receipt?.results ?? []).map(row => ({
    uuid: row.uuid,
    result: accountResult(result.status === 'uncertain' && row.outcome === 'pending' ? 'unknown' : row.outcome, row.reason, typeof where === 'string' ? where : where(row.uuid)),
  }));
}

const toneOrder: ResultTone[] = ['warning', 'failed', 'skipped', 'same', 'done'];

/** The badge on one change's card in the results. */
export function requestStatus(result: ReviewedEditResult, where: string): {label: string; tone: ResultTone} {
  if (result.status === 'not_started') return {label: 'Not sent', tone: 'skipped'};
  const rows = resultRows(result, where).map(row => row.result);
  if (!rows.length) return result.status === 'completed' ? {label: 'Done', tone: 'done'} : {label: 'Not done', tone: 'failed'};
  const count = (tone: ResultTone) => rows.filter(row => row.tone === tone).length;
  const done = count('done') + count('same');
  if (done === rows.length) return {label: 'Done', tone: 'done'};
  const tone = toneOrder.find(item => count(item) > 0)!;
  const parts = [done && `${done} done`, count('warning') && `${count('warning')} not confirmed`, count('failed') && `${count('failed')} not changed`, count('skipped') && `${count('skipped')} skipped`].filter(Boolean) as string[];
  return {label: parts.length === 1 && !done ? rows.find(row => row.tone === tone)!.word : parts.join(' · '), tone};
}

const listed = (parts: string[]) => parts.length < 2 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`;

/** The banner above the results: all done, or one sentence of what needs a look. */
export function resultSummary(results: ReviewedEditResult[]): {tone: 'done' | 'warning'; title: string; text: string} {
  const totals = {changed: 0, unknown: 0, failed: 0, skipped: 0};
  let notSent = 0, notDone = 0;
  for (const result of results) {
    if (result.status === 'not_started') { notSent++; continue; }
    if (!result.receipt?.results.length && result.status !== 'completed') { notDone++; continue; }
    for (const row of result.receipt?.results ?? []) {
      if (row.outcome === 'updated' || row.outcome === 'deleted') totals.changed++;
      else if (row.outcome === 'unknown' || row.outcome === 'pending') totals.unknown++;
      else if (row.outcome === 'failed') totals.failed++;
      else if (row.outcome === 'skipped') totals.skipped++;
    }
  }
  if (!totals.unknown && !totals.failed && !totals.skipped && !notSent && !notDone) {
    return {tone: 'done', title: 'All changes are done', text: 'MUM checked each server afterwards, and the new settings are in place.'};
  }
  const parts = [
    totals.changed ? `${totals.changed} ${totals.changed === 1 ? 'account' : 'accounts'} changed` : '',
    totals.unknown ? `${totals.unknown} could not be confirmed` : '',
    totals.failed ? `${totals.failed} ${totals.failed === 1 ? 'was' : 'were'} not changed` : '',
    totals.skipped ? `${totals.skipped} ${totals.skipped === 1 ? 'was' : 'were'} skipped` : '',
    notDone ? `${notDone} ${notDone === 1 ? 'change was' : 'changes were'} not done` : '',
    notSent ? `${notSent} ${notSent === 1 ? 'change was' : 'changes were'} not sent` : '',
  ].filter(Boolean);
  return {tone: 'warning', title: 'Some changes need a look', text: asSentence(listed(parts))};
}

/** What each kind of edit is called on screen, for results read back later. */
export const editActionLabels: Record<string, string> = {
  update_libraries: 'Library access', extend_access: 'Expiration', set_expiration: 'Expiration', clear_expiration: 'Expiration',
  link_local: 'Linked accounts', unlink_local: 'Linked accounts', move_local: 'Linked accounts', delete_users: 'Delete users',
  set_4k_transcode: '4K transcoding', set_purge_protection: 'Purge protection', disable_access: 'Disable access', enable_access: 'Re-enable access',
  update_features: 'Features', set_plex_home: 'Plex Home',
};

/**
 * Which changes share a card: every change on one server goes in that
 * server's card, placed where its first change was. A change that is not on
 * one server keeps a card of its own.
 */
export function reviewCardGroups(requests: ReviewedEdit[]): number[][] {
  const groups: number[][] = [];
  const byServer = new Map<number, number[]>();
  requests.forEach((request, index) => {
    const id = request.server?.id;
    if (id === undefined) { groups.push([index]); return; }
    const group = byServer.get(id);
    if (group) { group.push(index); return; }
    const created = [index];
    byServer.set(id, created);
    groups.push(created);
  });
  return groups;
}
