import {useEffect, useMemo, useState} from 'react';
import {Input} from '../ui/input';
import {Label} from '../ui/label';
import {Spinner} from '../ui/spinner';
import {AvatarName} from './AccountAvatar';
import {fetchMUMAccounts, type MUMAccountOption} from '../../lib/mumAccounts';

const everyone = () => true;

// Choosing one MUM account, by searching or from the list. Accounts that
// offered refuses are left out. Mount it when it is needed: it reads the
// accounts once, with load where the people offered aren't every MUM account.
export function MUMAccountPicker({id, offered = everyone, load = fetchMUMAccounts, selected, onSelect}: {
  id: string; offered?: (account: MUMAccountOption) => boolean; load?: () => Promise<MUMAccountOption[]>;
  selected: MUMAccountOption | null; onSelect: (account: MUMAccountOption | null) => void;
}) {
  const [accounts, setAccounts] = useState<MUMAccountOption[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  useEffect(() => {
    let cancelled = false;
    load().then(list => { if (!cancelled) setAccounts(list); }, e => { if (!cancelled) setError(e instanceof Error ? e.message : 'MUM accounts are unavailable.'); });
    return () => { cancelled = true; };
  }, [load]);
  const match = (words: string) => (accounts ?? []).filter(a => offered(a) && (!words || [a.displayName, a.username, a.email].some(v => v?.toLowerCase().includes(words))));
  const shown = useMemo(() => match(query.trim().toLowerCase()), [accounts, offered, query]);
  // A choice the search hides is no longer the choice.
  const search = (text: string) => {
    setQuery(text);
    if (selected && !match(text.trim().toLowerCase()).some(a => a.uuid === selected.uuid)) onSelect(null);
  };
  if (error) return <p className="text-sm text-destructive">{error}</p>;
  if (!accounts) return <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading MUM accounts…</div>;
  return <div className="space-y-4">
    <div className="space-y-2">
      <Label htmlFor={`${id}-search`}>MUM account</Label>
      <Input id={`${id}-search`} type="search" autoComplete="off" placeholder="Search by name or email" value={query} onChange={event => search(event.target.value)} />
    </div>
    {shown.length === 0 ? <p className="text-sm text-muted-foreground">No MUM accounts match.</p> : (
      <div role="radiogroup" aria-label="MUM accounts" className="flex max-h-72 flex-col gap-2 overflow-y-auto">
        {shown.map(account => (
          <label key={account.uuid} className={`flex cursor-pointer items-center justify-between gap-3 rounded border px-3 py-2 text-sm ${selected?.uuid === account.uuid ? 'border-primary bg-primary/10' : 'border'}`}>
            <span className="min-w-0">
              <span className="block truncate font-medium"><AvatarName url={account.avatarUrl} name={account.displayName} /></span>
              {account.email && <span className="block truncate text-xs text-muted-foreground">{account.email}</span>}
            </span>
            <input type="radio" name={id} className="radio radio-primary" checked={selected?.uuid === account.uuid} onChange={() => onSelect(account)} />
          </label>
        ))}
      </div>
    )}
  </div>;
}
