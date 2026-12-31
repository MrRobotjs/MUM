import type { ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faBan, faBoxArchive, faPlay, faTrash, faXmark } from '@fortawesome/free-solid-svg-icons';
import { Button } from '../ui/button';
import { Card, CardContent } from '../ui/card';
import type { InviteAction } from '../../lib/inviteSelection';

const buttons: { action: InviteAction; label: string; icon: ReactNode; destructive?: boolean }[] = [
  { action: 'enable', label: 'Enable', icon: <FontAwesomeIcon icon={faPlay} /> },
  { action: 'disable', label: 'Disable', icon: <FontAwesomeIcon icon={faBan} /> },
  { action: 'archive', label: 'Archive', icon: <FontAwesomeIcon icon={faBoxArchive} />, destructive: true },
  { action: 'purge', label: 'Delete permanently', icon: <FontAwesomeIcon icon={faTrash} />, destructive: true },
];

type InviteSelectionBarProps = {
  count: number;
  /** The invites each action would change. */
  actions: Record<InviteAction, number[]>;
  busy: boolean;
  /** Left out when every invite on the page is chosen. */
  onSelectAll?: () => void;
  /** There are more invites on other pages. */
  paged: boolean;
  onClear: () => void;
  onAction: (action: InviteAction) => void;
};

/** What can be done with the chosen invites. It stays in view while the list scrolls. */
export function InviteSelectionBar({ count, actions, busy, onSelectAll, paged, onClear, onAction }: InviteSelectionBarProps) {
  return (
    <Card role="toolbar" aria-label="Chosen invites" className="sticky top-0 z-20 py-3">
      <CardContent className="flex flex-wrap items-center gap-2 px-3 sm:px-4">
        <span role="status" className="text-sm font-medium">{count} selected</span>
        {onSelectAll ? <Button type="button" variant="ghost" size="sm" onClick={onSelectAll}>{paged ? 'Select this page' : 'Select all'}</Button> : null}
        <Button type="button" variant="ghost" size="icon-sm" className="ml-auto sm:order-last sm:ml-0" aria-label="Clear selection" title="Clear selection" onClick={onClear}><FontAwesomeIcon icon={faXmark} /></Button>
        <div className="flex w-full gap-2 sm:ml-auto sm:w-auto">
          {buttons.filter(({ action }) => actions[action].length > 0).map(({ action, label, icon, destructive }) => (
            <Button key={action} type="button" variant="outline" size="sm" disabled={busy} className={destructive ? 'flex-1 text-destructive sm:flex-none' : 'flex-1 sm:flex-none'} onClick={() => onAction(action)}>{icon}{label}</Button>
          ))}
        </div>
      </CardContent>
    </Card>
  );
}
