import { useEffect, useRef, useState } from 'react';
import { useAuth } from '../../contexts/AuthContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { getUserAuthenticator, turnOffUserAuthenticator } from '../../lib/authenticator';
import { Button } from '../ui/button';
import { Card, CardContent } from '../ui/card';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { AuthenticatorOnMark } from './AuthenticatorCard';
import { ConfirmAction, SettingHeader, SettingNotice, type Notice } from './AccountSettings';

/** For the owner, on someone else's page: turns their authenticator app off when they lost their phone and recovery codes. */
export function UserAuthenticatorCard({ target, name }: { target: string; name: string }) {
  const { user, isOwner } = useAuth();
  const { formatTimestamp } = useAccountDisplay();
  const shown = isOwner && target !== user?.uuid;
  const [state, setState] = useState<{ enabled: boolean; enabledAt: string | null } | null>(null);
  const [notice, setNotice] = useState<Notice>(null);
  const [confirming, setConfirming] = useState(false);
  const [password, setPassword] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const run = useRef(0);

  const load = async () => {
    const current = ++run.current;
    try {
      const value = await getUserAuthenticator(target);
      if (current === run.current) { setState(value); setNotice(null); }
    } catch {
      if (current === run.current) setNotice({ text: 'Could not read their authenticator app.', error: true });
    }
  };
  useEffect(() => {
    setState(null); setNotice(null); setConfirming(false); setPassword('');
    if (shown) void load();
    return () => { run.current++; };
  }, [target, shown]);
  if (!shown) return null;

  const turnOff = async () => {
    if (busy) return;
    const current = run.current;
    setBusy(true);
    setProblem('');
    try {
      await turnOffUserAuthenticator(target, password);
      if (current === run.current) { setConfirming(false); setState({ enabled: false, enabledAt: null }); setNotice({ text: `Turned off. ${name} was signed out everywhere.` }); }
    } catch (error) {
      if (current === run.current) setProblem(error instanceof Error ? error.message : 'Could not turn it off.');
    } finally {
      setPassword('');
      setBusy(false);
    }
  };
  return <Card>
    <SettingHeader title="Authenticator app" summary={state ? (state.enabled ? <AuthenticatorOnMark /> : 'Off') : notice ? 'Unavailable' : 'Loading…'}
      info={<><p>When it’s on, this person enters a code from their phone after their password or media server login.</p><p>Turn it off for someone who lost their phone and their recovery codes. They can set it up again.</p></>}
      action={state?.enabled && <Button type="button" variant="destructive" size="sm" onClick={() => { setPassword(''); setProblem(''); setConfirming(true); }}>Turn off</Button>} />
    {(state?.enabled || notice) && <CardContent>
      {state?.enabled && <p className="text-sm text-muted-foreground">Since {formatTimestamp(state.enabledAt, 'date')}. Only the owner can turn it off for someone else. Nobody can see their codes.</p>}
      <SettingNotice notice={notice} onRetry={() => void load()} />
    </CardContent>}
    <ConfirmAction open={confirming} onOpenChange={setConfirming} destructive title={`Turn off ${name}’s authenticator app?`} confirmLabel="Turn off" busy={busy} confirmDisabled={password.length < 12} onConfirm={() => void turnOff()}>
      <p>{name} can then sign in without a code, and is signed out everywhere now. Make sure it’s really {name} who asked, for example by calling.</p>
      <form className="space-y-2" onSubmit={(event) => { event.preventDefault(); if (password.length >= 12) void turnOff(); }}>
        <Label htmlFor="authenticator-owner-password" className="text-foreground">Your MUM password</Label>
        <Input id="authenticator-owner-password" className="text-foreground" type="password" autoFocus autoComplete="current-password" maxLength={1024} value={password} disabled={busy} onChange={(event) => setPassword(event.target.value)} />
      </form>
      {problem && <p role="alert" className="text-destructive">{problem}</p>}
    </ConfirmAction>
  </Card>;
}
