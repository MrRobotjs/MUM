import {useEffect, useRef, type ReactNode} from 'react';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faArrowRight, faRightLeft} from '@fortawesome/free-solid-svg-icons';
import {Button} from '../ui/button';
import {Card, CardContent} from '../ui/card';
import {CardActions} from '../common/CardActions';
import {AvatarName} from './AccountAvatar';
import {ServiceSettingIcon} from './AccountSettings';
import {getServiceMeta} from '@/config/mediaServiceMetadata';
import {serverColorStyle} from '@/lib/serverColor';
import {cn} from '@/lib/utils';
import {moveNotes, moveSentence, movingAccount, type MoveDraft, type MoveSide} from '../../lib/accountMove';
import type {ProfileServiceAccount} from '../../lib/serviceAccounts';

function AccountRow({account, moving, arriving, onPick}: {account: ProfileServiceAccount; moving?: boolean; arriving?: boolean; onPick?: () => void}) {
  const body = <>
    <ServiceSettingIcon serviceType={account.service_type} />
    <span className="min-w-0 flex-1 text-left">
      <span className="block truncate font-medium"><AvatarName url={account.avatar_url} name={account.external_username || 'Unnamed account'} /></span>
      <span className="block truncate text-xs text-muted-foreground">{getServiceMeta(account.service_type).label} • {account.server_name}</span>
    </span>
    {moving && <span className="text-xs font-medium text-primary">Moving</span>}
    {arriving && <span className="text-xs font-medium text-primary">Arrives here</span>}
  </>;
  const className = cn('flex w-full items-center gap-3 rounded-md border p-3 text-sm',
    moving && 'border-2 border-primary', arriving && 'border-dashed border-primary');
  return onPick
    ? <button type="button" style={serverColorStyle(account.service_type, account.server_color)} className={cn(className, 'hover:bg-accent')} aria-pressed={moving} onClick={onPick}>{body}</button>
    : <div style={serverColorStyle(account.service_type, account.server_color)} className={className}>{body}</div>;
}

function Side({label, side, children}: {label: string; side: MoveSide; children: ReactNode}) {
  return <div className="flex min-w-0 flex-col gap-2 rounded-lg border bg-surface p-4">
    <span className="text-xs font-medium tracking-wide text-muted-foreground uppercase">{label}</span>
    <span className="truncate font-semibold">{side.name}</span>
    {children}
  </div>;
}

// A server account about to move from one MUM account to another: From on
// the left, an arrow, To on the right. The person picks which of From's
// accounts moves, can reverse the direction, and confirms.
export function AccountMovePreview({draft, busy, blocked, onPick, onReverse, onCancel, onConfirm}: {
  draft: MoveDraft; busy: boolean;
  // Why the move can't happen, shown instead of the confirm button.
  blocked?: string | null;
  onPick: (service: string) => void; onReverse?: () => void; onCancel: () => void; onConfirm: () => void;
}) {
  const moving = movingAccount(draft);
  const card = useRef<HTMLDivElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  // It opens below the list it was started from, so it brings itself into
  // view and takes focus once, when it opens.
  useEffect(() => {
    card.current?.scrollIntoView({behavior: 'smooth', block: 'start'});
    heading.current?.focus({preventScroll: true});
  }, []);
  return <Card ref={card} className="scroll-mt-4 border-primary/50">
    <CardContent className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 ref={heading} tabIndex={-1} className="font-semibold outline-none">Move a server account</h3>
        {onReverse && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={onReverse}><FontAwesomeIcon icon={faRightLeft} />Move the other way</Button>}
      </div>
      <div className="grid items-stretch gap-3 sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]">
        <Side label="From" side={draft.from}>
          {draft.from.accounts.map(account => <AccountRow key={account.uuid} account={account} moving={account.uuid === moving.uuid} onPick={busy || account.uuid === moving.uuid ? undefined : () => onPick(account.uuid)} />)}
        </Side>
        <div className="flex flex-col items-center justify-center gap-1 text-primary" aria-label="moves to">
          <FontAwesomeIcon icon={faArrowRight} className="size-6 rotate-90 sm:rotate-0" />
          <span className="text-xs font-medium">moves to</span>
        </div>
        <Side label="To" side={draft.to}>
          {draft.to.accounts.map(account => <AccountRow key={account.uuid} account={account} />)}
          <AccountRow account={moving} arriving />
        </Side>
      </div>
      <p className="rounded-md bg-muted p-3 text-sm">{moveSentence(draft)}</p>
      <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
        {moveNotes(draft).map(note => <li key={note}>{note}</li>)}
      </ul>
      {blocked && <p className="text-sm text-destructive">{blocked}</p>}
      <CardActions>
        <Button type="button" variant="outline" disabled={busy} onClick={onCancel}>Cancel</Button>
        {!blocked && <Button type="button" disabled={busy} onClick={onConfirm}>{busy ? 'Moving…' : `Move to ${draft.to.name}`}</Button>}
      </CardActions>
    </CardContent>
  </Card>;
}

export default AccountMovePreview;
