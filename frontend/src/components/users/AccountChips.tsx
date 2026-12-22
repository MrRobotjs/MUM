import { useState } from 'react';
import { Button } from '../ui/button';
import { cn } from '@/lib/utils';
import { UserAvatar } from './UserAvatar';

/** An account as a chip: its picture (initials for a MUM account) and name. */
export type ChipAccount = { uuid: string; name: string; avatarUrl: string | null; mum?: boolean; serviceType: string; serverName?: string };

export const AccountAvatar = ({ account, small = false, stacked = false }: { account: ChipAccount; small?: boolean; stacked?: boolean }) => (
  <UserAvatar
    user={{ avatar_url: account.mum ? null : account.avatarUrl, display_name: account.name, user_type: account.mum ? 'local' : 'service', service_type: account.serviceType }}
    className={stacked ? 'size-6 text-xs ring-0' : small ? 'size-6 text-sm' : undefined}
  />
);

/** The accounts a card is about, a few at a time with "+N more". */
export function AccountChips({ accounts, limit = 6, className }: { accounts: ChipAccount[]; limit?: number; className?: string }) {
  const [all, setAll] = useState(false);
  const shown = all ? accounts : accounts.slice(0, limit);
  return (
    <div className={cn('flex flex-wrap items-center gap-2', className)}>
      {shown.map(account => (
        <span key={account.uuid} title={account.serverName || undefined} className="inline-flex items-center gap-1.5 rounded-full bg-muted/60 py-0.5 pr-2.5 pl-0.5 text-xs">
          <AccountAvatar account={account} small />{account.name}
        </span>
      ))}
      {!all && accounts.length > limit && <Button type="button" variant="outline" size="sm" className="h-7 rounded-full text-xs" onClick={() => setAll(true)}>+{accounts.length - limit} more</Button>}
    </div>
  );
}

/**
 * The accounts on a card as overlapping pictures, styled like the user cards'
 * server stack: up to three pictures (two on a phone), then a "+N" circle,
 * then the count.
 */
export function AccountStack({ accounts, className }: { accounts: ChipAccount[]; className?: string }) {
  const shown = accounts.slice(0, 3);
  const names = accounts.map(account => account.name).join(', ');
  return (
    <span title={names}
      className={cn('inline-flex max-w-full min-w-0 items-center gap-2 rounded-full border border-border bg-muted/40 py-1 pr-3 pl-1 text-xs font-semibold', className)}>
      <span className="flex shrink-0" aria-hidden>
        {shown.map((account, index) => (
          // A phone shows two pictures, wider screens three.
          <span key={account.uuid} className={cn('size-7 rounded-full border-2 border-surface bg-surface', index > 0 && '-ml-2', index === 2 ? 'hidden sm:flex' : 'flex')}>
            <AccountAvatar account={account} stacked />
          </span>
        ))}
        {accounts.length > 2 && (
          <span className="-ml-2 flex size-7 items-center justify-center rounded-full border-2 border-surface bg-muted text-[10px] sm:hidden">+{accounts.length - 2}</span>
        )}
        {accounts.length > shown.length && (
          <span className="-ml-2 hidden size-7 items-center justify-center rounded-full border-2 border-surface bg-muted text-[10px] sm:flex">+{accounts.length - shown.length}</span>
        )}
      </span>
      <span className={accounts.length === 1 ? 'truncate' : 'whitespace-nowrap'}>{accounts.length === 1 ? accounts[0].name : `${accounts.length} accounts`}</span>
    </span>
  );
}
