import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';

import { useAlerts } from '../../contexts';
import { getServiceLinks, linkServiceAccount, unlinkServiceAccount, type ServiceLink, type ServiceLinks } from '../../lib/serviceSignIn';
import { ApiError } from '../../util/apiClient';
import { Alert, AlertDescription } from '../ui/alert';
import { Button } from '../ui/button';
import { Card, CardContent } from '../ui/card';
import { ConfirmAction, ServiceSettingIcon, SettingHeader, SettingIcon } from './AccountSettings';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faServer } from '@fortawesome/free-solid-svg-icons';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { Spinner } from '@/components/ui/spinner';
import { AvatarName } from './AccountAvatar';
import { serverColorStyle } from '@/lib/serverColor';
import { startPlexAccountLink, pollPlexAccountLink, confirmPlexAccountLink } from '../../lib/plexConnection';
import { startTofaSignIn, checkTofaLink, cancelTofaSignIn } from '../../lib/tofaSignIn';
import { getServiceIcon } from '../../config/mediaServiceMetadata';

const message = (err: unknown) => {
  if (err instanceof ApiError) {
    const payload = err.payload && typeof err.payload === 'object' && 'error' in err.payload ? (err.payload.error as { message?: string })?.message : undefined;
    return payload || err.message;
  }
  return err instanceof Error ? err.message : 'Unexpected error';
};

// ServiceLinksList shows the caller's linked server accounts. Accounts on
// their servers, active or disabled, are managed by the server's
// administrators; only one gone from its server could be unlinked here.
export const ServiceLinksList = ({ links, busy, onUnlink }: { links: ServiceLink[]; busy: boolean; onUnlink: (link: ServiceLink) => void }) => (
  links.length === 0 ? (
    <p className="text-sm text-muted-foreground">No media server accounts are linked to your MUM account.</p>
  ) : (
    <ul className="divide-y rounded-md border">
      {links.map((link) => (
        <li key={link.serviceUuid} style={serverColorStyle(link.serverType, link.serverColor)} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 p-3 text-sm sm:flex-nowrap">
          <div className="flex min-w-0 basis-full items-center gap-3 sm:basis-auto">
            <ServiceSettingIcon serviceType={link.serverType} />
            <div className="min-w-0">
            <p className="truncate font-medium text-foreground">{link.serverName}</p>
            <p className="text-xs text-muted-foreground"><AvatarName key={link.serviceUuid} url={link.avatarUrl} name={link.username || 'Unnamed account'} /></p>
            </div>
          </div>
          {link.canUnlink ? (
            <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => onUnlink(link)}>Unlink</Button>
          ) : (
            <span className="pl-11 text-xs text-muted-foreground sm:pl-0">Managed by your server's admins</span>
          )}
        </li>
      ))}
    </ul>
  )
);

export const ServiceLinksCard = () => {
  const { success } = useAlerts();
  const [state, setState] = useState<ServiceLinks | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({ server: '', username: '', password: '' });
  const [open, setOpen] = useState(false);
  const [unlinking, setUnlinking] = useState<ServiceLink | null>(null);
  const load = useRef(0);
  const plexRun = useRef(0);
  const tofaRun = useRef(0);
  const tofaAttempt = useRef<string | null>(null);
  const [tofaCode, setTofaCode] = useState<{ code: string; url: string } | null>(null);

  const refresh = useCallback(async () => {
    const run = ++load.current;
    try {
      const value = await getServiceLinks();
      if (run === load.current) { setState(value); setError(null); }
    } catch (err) {
      if (run === load.current) setError(message(err));
    }
  }, []);

  useEffect(() => {
    void refresh();
    return () => { load.current++; plexRun.current++; tofaRun.current++; if (tofaAttempt.current) void cancelTofaSignIn(tofaAttempt.current).catch(() => undefined); };
  }, [refresh]);

  const server = state?.servers.find((s) => String(s.id) === form.server);

  const link = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!server || server.type === 'plex' || server.type === 'tofa') return;
    setBusy(true);
    setError(null);
    try {
      await linkServiceAccount(server.id, form.username, form.password);
      setForm({ server: '', username: '', password: '' });
      setOpen(false);
      success(`${server.name} account linked`);
      await refresh();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  };

  const unlink = async (target: ServiceLink) => {
    setBusy(true);
    setError(null);
    try {
      await unlinkServiceAccount(target.serviceUuid);
      success(`${target.serverName} account unlinked`);
      await refresh();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
      setUnlinking(null);
    }
  };

  const linkPlex = async () => {
    const run = ++plexRun.current;
    const popup = window.open('', 'mum-plex-connect', 'width=600,height=750');
    setBusy(true); setError(null);
    let confirming = false;
    try {
      let attempt = await startPlexAccountLink();
      if (run !== plexRun.current) return;
      if (popup && !popup.closed) { popup.opener = null; popup.location.href = attempt.authorization_url!; }
      else window.open(attempt.authorization_url!, '_blank', 'noopener');
      while (attempt.status === 'pending') {
        await new Promise(resolve => window.setTimeout(resolve, 2100));
        if (run !== plexRun.current) return;
        if (Date.parse(attempt.expires_at) <= Date.now()) throw new Error('Plex authorization expired. Try again.');
        attempt = await pollPlexAccountLink(attempt);
        if (attempt.status === 'pending' && popup?.closed) throw new Error('The Plex window was closed before approval.');
      }
      if (run !== plexRun.current) return;
      confirming = true;
      await confirmPlexAccountLink(attempt);
      if (run !== plexRun.current) return;
      success('Plex account linked'); setForm({ server: '', username: '', password: '' }); setOpen(false); await refresh();
    } catch (err) {
      if (run === plexRun.current) {
        if (confirming && !(err instanceof ApiError && err.status >= 400 && err.status < 500)) {
          await refresh();
          setError('The link result could not be confirmed. Check the linked accounts list before trying again.');
        } else setError(message(err));
      }
    } finally {
      if (popup && !popup.closed) popup.close();
      if (run === plexRun.current) setBusy(false);
    }
  };

  const cancelTofa = async () => {
    tofaRun.current++;
    const id = tofaAttempt.current; tofaAttempt.current = null;
    if (id) await cancelTofaSignIn(id).catch(() => undefined);
    setTofaCode(null); setBusy(false); await refresh();
  };

  const linkTofa = async () => {
    const run = ++tofaRun.current;
    setBusy(true); setError(null);
    try {
      const attempt = await startTofaSignIn(false, true);
      if (run !== tofaRun.current) { void cancelTofaSignIn(attempt.id).catch(() => undefined); return; }
      tofaAttempt.current = attempt.id;
      setTofaCode({ code: attempt.code, url: attempt.verificationUrl });
      let interval = attempt.interval * 1000;
      while (Date.now() < Date.parse(attempt.expiresAt)) {
        await new Promise(resolve => window.setTimeout(resolve, interval));
        if (run !== tofaRun.current) return;
        let result: 'pending' | 'linked';
        try { result = await checkTofaLink(attempt.id); }
        catch (err) { if (err instanceof ApiError && err.status === 429) { interval = Math.min(interval + 5000, 300000); continue; } throw err; }
        if (result === 'linked') {
          if (run !== tofaRun.current) return;
          tofaAttempt.current = null; setTofaCode(null); setForm({ server: '', username: '', password: '' }); setOpen(false); success('Tofa account linked'); await refresh(); return;
        }
      }
      throw new Error('Tofa authorization expired. Try again.');
    } catch (err) {
      if (run === tofaRun.current) { await refresh(); setError(message(err)); }
    } finally {
      if (run === tofaRun.current) { tofaAttempt.current = null; setTofaCode(null); setBusy(false); }
    }
  };

  const canLink = Boolean(state && state.servers.length > 0);
  return (
    <Card>
      <SettingHeader title="Media servers" icon={<SettingIcon className="bg-muted text-muted-foreground"><FontAwesomeIcon icon={faServer} /></SettingIcon>}
        info={<>
          <p>Linked accounts can sign you in when media server sign-in is enabled. Linking or unlinking does not change your access on the media server.</p>
          <p>Your server's admins manage these links. You can link more of your own accounts here; ask an admin to unlink one.</p>
        </>}
        action={canLink && <Button type="button" variant="outline" size="sm" aria-expanded={open} disabled={busy} onClick={() => { setOpen(!open); setForm({ server: '', username: '', password: '' }); }}>{open ? 'Cancel' : 'Link account'}</Button>} />
      <CardContent className="space-y-4">
        {state && !state.serviceSignIn && <p className="text-sm text-muted-foreground">Media server sign-in is disabled for your MUM account. You can still link accounts.</p>}
        {error && (
          <Alert variant="destructive">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        {state === null ? (
          !error && <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading linked accounts...</div>
        ) : (
          <>
            <ServiceLinksList links={state.links} busy={busy} onUnlink={setUnlinking} />
            {canLink && open && (
              <div className="space-y-4">
              <form className="space-y-4" onSubmit={link}>
                <div className="space-y-2">
                  <Label htmlFor="link-server">Server</Label>
                  <Select value={form.server} disabled={busy} onValueChange={(value) => setForm({ server: value, username: '', password: '' })}>
                    <SelectTrigger id="link-server" className="w-full">
                      <SelectValue placeholder="Choose a server" />
                    </SelectTrigger>
                    <SelectContent>
                      {state.servers.map((s) => (
                        <SelectItem key={s.id} value={String(s.id)}><span className="inline-flex items-center gap-2"><span style={serverColorStyle(s.type, s.color)}>{getServiceIcon(s.type, 'size-4')}</span><span>{s.name}</span></span></SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                {server && server.type !== 'plex' && server.type !== 'tofa' && <>
                <div className="space-y-2">
                  <Label htmlFor="link-username">{server?.type === 'komga' ? 'Email' : 'Username'}</Label>
                  <Input id="link-username" autoComplete="off" value={form.username} required maxLength={255} onChange={(event) => setForm((prev) => ({ ...prev, username: event.target.value }))} />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="link-password">Password</Label>
                  <Input id="link-password" type="password" autoComplete="off" value={form.password} required maxLength={1024} onChange={(event) => setForm((prev) => ({ ...prev, password: event.target.value }))} />
                </div>
                <Button type="submit" disabled={busy || !server}>{busy ? 'Checking…' : 'Link account'}</Button>
                </>}
                {server && (server.type === 'plex' || server.type === 'tofa') && <p className="text-sm text-muted-foreground">This may link your account on other configured {server.type === 'plex' ? 'Plex' : 'Tofa'} servers too.</p>}
                {server?.type === 'plex' && <Button type="button" variant="outline" disabled={busy} onClick={() => void linkPlex()}>Link Plex account</Button>}
                {server?.type === 'tofa' && !tofaCode && <Button type="button" variant="outline" disabled={busy} onClick={() => void linkTofa()}>Link Tofa account</Button>}
                {server?.type === 'tofa' && tofaCode && <div className="space-y-2 text-sm"><p>Enter this code on the Tofa approval page:</p><p className="font-mono text-xl">{tofaCode.code}</p><a href={tofaCode.url} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" className="text-primary hover:underline">Open Tofa approval page</a><div><Button type="button" variant="outline" size="sm" onClick={() => void cancelTofa()}>Cancel</Button></div></div>}
              </form>
              </div>
            )}
          </>
        )}
      </CardContent>
      <ConfirmAction open={unlinking !== null} onOpenChange={value => { if (!value) setUnlinking(null); }} title={`Unlink ${unlinking?.serverName ?? 'this'} account?`} confirmLabel="Unlink" destructive busy={busy}
        onConfirm={() => { if (unlinking) void unlink(unlinking); }}>
        You will no longer be able to sign in to MUM with {unlinking?.username || 'this account'} on {unlinking?.serverName ?? 'this server'}. Your access on that server does not change.
      </ConfirmAction>
    </Card>
  );
};

export default ServiceLinksCard;
