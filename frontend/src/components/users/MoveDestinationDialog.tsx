import {useEffect, useMemo, useState} from 'react';
import {Button} from '../ui/button';
import {Input} from '../ui/input';
import {Label} from '../ui/label';
import {Spinner} from '../ui/spinner';
import {ResponsiveDialog} from '../ui/responsive-dialog';
import {AvatarName} from './AccountAvatar';
import {fetchMUMAccounts, type MUMAccountOption} from '../../lib/mumAccounts';
import { faArrowRightArrowLeft } from '@fortawesome/free-solid-svg-icons';

// Choosing the MUM account a server account moves to. The account it belongs
// to now is not offered.
export function MoveDestinationDialog({open, accountName, exclude, onClose, onChoose}: {
  open: boolean; accountName: string; exclude: string;
  onClose: () => void; onChoose: (account: MUMAccountOption) => void;
}) {
  const [accounts, setAccounts] = useState<MUMAccountOption[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState('');
  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setAccounts(null); setError(null); setQuery(''); setSelected('');
    fetchMUMAccounts().then(list => { if (!cancelled) setAccounts(list); }, e => { if (!cancelled) setError(e instanceof Error ? e.message : 'MUM accounts are unavailable.'); });
    return () => { cancelled = true; };
  }, [open]);
  const shown = useMemo(() => {
    const words = query.trim().toLowerCase();
    return (accounts ?? []).filter(a => a.uuid !== exclude && (!words || [a.displayName, a.username, a.email].some(v => v?.toLowerCase().includes(words))));
  }, [accounts, exclude, query]);
  const choice = shown.find(a => a.uuid === selected);
  return <ResponsiveDialog icon={faArrowRightArrowLeft} open={open} onOpenChange={value => { if (!value) onClose(); }}
    title="Move to another account"
    description={`Choose the MUM account ${accountName} moves to. You'll see the move before anything changes.`}
    footer={[
      <Button key="cancel" variant="outline" onClick={onClose}>Cancel</Button>,
      <Button key="next" disabled={!choice} onClick={() => { if (choice) onChoose(choice); }}>Preview the move</Button>,
    ]}>
    {error ? <p className="text-sm text-destructive">{error}</p> : !accounts ? (
      <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading MUM accounts…</div>
    ) : <div className="space-y-4">
      <div className="space-y-2">
        <Label htmlFor="move-destination-search">MUM account</Label>
        <Input id="move-destination-search" type="search" autoComplete="off" placeholder="Search by name or email" value={query} onChange={event => setQuery(event.target.value)} />
      </div>
      {shown.length === 0 ? <p className="text-sm text-muted-foreground">No MUM accounts match.</p> : (
        <div role="radiogroup" aria-label="MUM accounts" className="flex max-h-72 flex-col gap-2 overflow-y-auto">
          {shown.map(account => (
            <label key={account.uuid} className={`flex cursor-pointer items-center justify-between gap-3 rounded border px-3 py-2 text-sm ${selected === account.uuid ? 'border-primary bg-primary/10' : 'border'}`}>
              <span className="min-w-0">
                <span className="block truncate font-medium"><AvatarName url={account.avatarUrl} name={account.displayName} /></span>
                {account.email && <span className="block truncate text-xs text-muted-foreground">{account.email}</span>}
              </span>
              <input type="radio" name="move-destination" className="radio radio-primary" checked={selected === account.uuid} onChange={() => setSelected(account.uuid)} />
            </label>
          ))}
        </div>
      )}
    </div>}
  </ResponsiveDialog>;
}

export default MoveDestinationDialog;
