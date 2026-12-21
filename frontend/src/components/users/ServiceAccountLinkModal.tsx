import { useEffect, useMemo, useState } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Spinner } from '@/components/ui/spinner';
import { pickerAccounts, pickerServers } from '../../lib/serviceAccountPicker';
import { ServiceSettingIcon } from './AccountSettings';
import { serverColorStyle } from '@/lib/serverColor';
import { faLink } from '@fortawesome/free-solid-svg-icons';

export type AvailableServiceAccount = {
  uuid: string;
  service_type?: string;
  server_name?: string;
  server_color?: string;
  external_username?: string;
  external_email?: string;
  avatar_url?: string | null;
  // The MUM account that owns it now, if any, and whether it can move here.
  owner?: { uuid: string; name: string } | null;
  can_move?: boolean;
};

type ServiceAccountLinkModalProps = {
  open: boolean;
  onClose: () => void;
  accounts: AvailableServiceAccount[];
  loading?: boolean;
  error?: Error | null;
  // Who the account is linked to, for the dialog's description.
  ownerName?: string;
  onSubmit: (accountUuid: string) => Promise<void> | void;
};

// Adding a server account: choose the server, find the user on it by name or
// email, select them and add them. An account another MUM account owns shows
// who; choosing it opens a move preview instead of linking straight away.
export const ServiceAccountLinkModal = ({ open, onClose, accounts, loading, error, ownerName, onSubmit }: ServiceAccountLinkModalProps) => {
  const servers = useMemo(() => pickerServers(accounts), [accounts]);
  const [server, setServer] = useState('');
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const shown = useMemo(() => pickerAccounts(accounts, server, query), [accounts, server, query]);

  // Start fresh each time; with only one server, it is already chosen.
  useEffect(() => {
    if (!open) return;
    setServer(current => servers.some(s => s.key === current) ? current : servers.length === 1 ? servers[0].key : '');
  }, [open, servers]);
  useEffect(() => { if (!open) { setQuery(''); setSelected(''); } }, [open]);
  useEffect(() => { if (!shown.some(a => a.uuid === selected)) setSelected(''); }, [shown, selected]);

  const choice = shown.find(a => a.uuid === selected);
  const handleSubmit = async () => {
    if (submitting || loading || error || !choice || choice.owner && !choice.can_move) return;
    setSubmitting(true);
    try {
      await onSubmit(choice.uuid);
      setSelected('');
    } finally {
      setSubmitting(false);
    }
  };

  const footer = [
    <Button key="cancel" variant="outline" onClick={onClose} disabled={submitting}>Cancel</Button>,
    <Button key="submit" onClick={() => void handleSubmit()} disabled={!choice || !!choice.owner && !choice.can_move || submitting || loading || !!error}>
      {submitting ? 'Adding…' : choice?.owner ? 'Move here…' : choice ? `Add ${choice.external_username || 'account'}` : 'Add account'}
    </Button>,
  ];

  const body = loading ? (
    <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading available service accounts…</div>
  ) : error ? (
    <div className="text-sm text-destructive">Failed to load accounts: {error.message}</div>
  ) : servers.length === 0 ? (
    <p className="text-sm text-muted-foreground">There are no server accounts to add. Sync a server to find new users.</p>
  ) : (
    <div className="space-y-4">
      <div className="space-y-2">
        <Label htmlFor="link-account-server">Server</Label>
        <Select value={server} onValueChange={value => { setServer(value); setSelected(''); }}>
          <SelectTrigger id="link-account-server" className="w-full"><SelectValue placeholder="Choose a server" /></SelectTrigger>
          <SelectContent>
            {servers.map(s => (
              <SelectItem key={s.key} value={s.key}>
                <span style={serverColorStyle(s.serviceType, accounts.find(account => account.service_type === s.serviceType && account.server_name === s.name)?.server_color)} className="flex items-center gap-2"><ServiceSettingIcon serviceType={s.serviceType} />{s.name} ({s.count})</span>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {server && <>
        <div className="space-y-2">
          <Label htmlFor="link-account-search">User</Label>
          <Input id="link-account-search" type="search" autoComplete="off" placeholder="Search by username or email" value={query} disabled={submitting} onChange={event => setQuery(event.target.value)} />
        </div>
        {shown.length === 0 ? (
          <p className="text-sm text-muted-foreground">No server accounts on this server match.</p>
        ) : (
          <div role="radiogroup" aria-label="Users" className="flex max-h-72 flex-col gap-2 overflow-y-auto">
            {shown.map(account => (
              <label key={account.uuid} className={`flex cursor-pointer items-center justify-between rounded border px-3 py-2 text-sm ${selected === account.uuid ? 'border-primary bg-primary/10' : 'border'}`}>
                <div className="min-w-0">
                  <div className="truncate font-medium">{account.external_username || 'Unnamed account'}</div>
                  {account.external_email && <div className="truncate text-xs text-muted-foreground">{account.external_email}</div>}
                  {account.owner && <div className="truncate text-xs text-muted-foreground">Belongs to <span className="font-medium text-foreground">{account.owner.name}</span>{account.can_move ? '' : " · you can't move it"}</div>}
                </div>
                <input type="radio" name="service-account" className="radio radio-primary" checked={selected === account.uuid} disabled={submitting || !!account.owner && !account.can_move} onChange={() => setSelected(account.uuid)} />
              </label>
            ))}
          </div>
        )}
      </>}
    </div>
  );

  return (
    <ResponsiveDialog icon={faLink}
      open={open}
      onOpenChange={value => { if (!value && !submitting) onClose(); }}
      title="Add a server account"
      description={`Choose a server, then the account to add to ${ownerName || 'this profile'}. An account that belongs to someone else moves here after you see a preview. This changes ownership in MUM only.`}
      footer={footer}
    >
      {body}
    </ResponsiveDialog>
  );
};

export default ServiceAccountLinkModal;
