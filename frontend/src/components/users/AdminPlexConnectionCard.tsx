import { useCallback, useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '../../contexts/AuthContext';
import { getAuthSnapshot, subscribeToAuthStore } from '../../store/authStore';
import { disconnectAdminPlex, readAdminPlexConnection, type AdminPlexConnection } from '../../lib/adminPlexConnection';
import { Card, CardContent } from '../ui/card';
import { Button } from '../ui/button';
import { ConfirmAction, ServiceSettingIcon, SettingHeader, SettingNotice, type Notice } from './AccountSettings';

// The person's linked Plex account, which signs them in with Plex.
// Administrators manage it: disconnecting stops Sign in with Plex until the
// person links Plex again themselves.
export function AdminPlexConnectionCard({ target, refreshUser }: { target: string; refreshUser: () => Promise<unknown> }) {
  const { user, isAdministrator } = useAuth();
  const session = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot);
  const actor = isAdministrator && session.accessToken ? user?.uuid : undefined;
  const [view, setView] = useState<AdminPlexConnection | null>(null);
  const [notice, setNotice] = useState<Notice>(null);
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const load = useCallback(async () => {
    if (!actor) return;
    setBusy(true);
    try { setView(await readAdminPlexConnection(actor, target)); setNotice(null); }
    catch (error) { setView(null); setNotice({ text: error instanceof Error ? error.message : 'Plex sign-in details are unavailable.', error: true }); }
    finally { setBusy(false); }
  }, [actor, target]);
  useEffect(() => { void load(); }, [load, session.accessToken]);
  const disconnect = async () => {
    if (!view || busy) return;
    setBusy(true);
    try {
      await disconnectAdminPlex(view);
      setNotice({ text: 'Plex sign-in disconnected. Their Plex sessions in MUM were signed out.' });
      try { await refreshUser(); } catch { /* the card reloads below */ }
    } catch (error) { setNotice({ text: error instanceof Error ? error.message : 'Plex sign-in could not be disconnected.', error: true }); }
    finally { setBusy(false); setConfirming(false); void load(); }
  };
  if (!actor) return null;
  const linked = view?.connection;
  return <Card>
    <SettingHeader title="Plex sign-in" icon={<ServiceSettingIcon serviceType="plex" />}
      summary={view ? linked ? `${linked.username} (Plex ID ${linked.account_id})` : 'Not linked' : busy ? 'Loading…' : 'Unavailable'}
      info={<p>The Plex account this person signs in to MUM with. Disconnecting stops Sign in with Plex for them until they link Plex again from their account page. Their Plex shares don't change.</p>}
      action={linked && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => setConfirming(true)}>Disconnect</Button>} />
    {notice && <CardContent><SettingNotice notice={notice} busy={busy} onRetry={notice.error ? () => void load() : undefined} /></CardContent>}
    <ConfirmAction open={confirming} onOpenChange={setConfirming} title="Disconnect Plex sign-in?" confirmLabel="Disconnect" destructive busy={busy} onConfirm={() => void disconnect()}>
      {view?.last_sign_in
        ? 'This is the only way this person signs in to MUM. After disconnecting they will not be able to sign in until they get another way, such as a MUM password.'
        : 'Sign in with Plex stops working for this person until they link Plex again.'} Their Plex shares don't change.
    </ConfirmAction>
  </Card>;
}
