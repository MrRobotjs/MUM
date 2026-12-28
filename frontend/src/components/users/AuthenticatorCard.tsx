import { useEffect, useRef, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCircleCheck } from '@fortawesome/free-solid-svg-icons';
import { useNavigate } from '@tanstack/react-router';
import { useAlerts } from '../../contexts/AlertContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { codeProblem, getAuthenticator, makeRecoveryCodes, turnOffAuthenticator, type Authenticator } from '../../lib/authenticator';
import { signOutHere } from '../../lib/signInApproval';
import { LOGIN_PATH } from '../../router/appLinks';
import { Button } from '../ui/button';
import { Card, CardContent } from '../ui/card';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { ConfirmAction, SettingHeader, SettingNotice } from './AccountSettings';
import { AuthenticatorSetupDialog } from './AuthenticatorSetupDialog';

export const AuthenticatorOnMark = () => <span className="inline-flex items-center gap-1.5 text-green-600 dark:text-green-400"><FontAwesomeIcon icon={faCircleCheck} aria-hidden="true" />On</span>;

/** Account Settings → Credentials: setting up an authenticator app, new recovery codes and turning it off. */
export function AuthenticatorCard() {
  const { success } = useAlerts();
  const navigate = useNavigate();
  const { formatTimestamp } = useAccountDisplay();
  const [state, setState] = useState<Authenticator | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [settingUp, setSettingUp] = useState(false);
  const [newCodes, setNewCodes] = useState<string[] | null>(null);
  const [asking, setAsking] = useState<'recovery-codes' | 'turn-off' | null>(null);
  const [code, setCode] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const live = useRef(true);

  const load = async () => {
    try {
      const value = await getAuthenticator();
      if (live.current) { setState(value); setLoadError(false); }
    } catch {
      if (live.current) setLoadError(true);
    }
  };
  useEffect(() => { live.current = true; void load(); return () => { live.current = false; }; }, []);

  const ask = (what: 'recovery-codes' | 'turn-off') => { setCode(''); setProblem(''); setAsking(what); };
  const send = async () => {
    if (busy || !asking) return;
    setBusy(true);
    setProblem('');
    try {
      if (asking === 'turn-off') {
        if (await turnOffAuthenticator(code)) {
          await signOutHere().catch(() => undefined);
          void navigate({ to: LOGIN_PATH, replace: true });
          return;
        }
        if (live.current) success('Authenticator app turned off.');
      } else {
        const codes = await makeRecoveryCodes(code);
        if (live.current) setNewCodes(codes);
      }
      if (live.current) { setAsking(null); await load(); }
    } catch (error) {
      if (live.current) { setCode(''); setProblem(codeProblem(error)); }
    } finally {
      if (live.current) setBusy(false);
    }
  };
  const turningOff = asking === 'turn-off';
  // On a phone both buttons don't fit beside the title, so this one goes below the text.
  const newCodesButton = (className: string) => <Button type="button" variant="outline" size="sm" className={className} onClick={() => ask('recovery-codes')}>New recovery codes</Button>;

  return <Card>
    <SettingHeader title="Authenticator app" summary={state ? (state.enabled ? <AuthenticatorOnMark /> : 'Off') : loadError ? 'Unavailable' : 'Loading…'}
      info={<>
        <p>After your password or media server login, MUM also asks for a 6-digit code from an app on your phone. Any authenticator app works, such as Google Authenticator, Microsoft Authenticator, 1Password or Aegis.</p>
        <p>Devices that are already signed in aren’t asked until they have to sign in again.</p>
        <p>If you lose your phone, a recovery code signs you in. Without those, the person who runs MUM can turn this off for you.</p>
      </>}
      action={state && (state.enabled
        ? <>
          {newCodesButton('hidden sm:inline-flex')}
          <Button type="button" variant="destructive" size="sm" onClick={() => ask('turn-off')}>Turn off</Button>
        </>
        : <Button type="button" size="sm" onClick={() => setSettingUp(true)}>Set up</Button>)} />
    {(state || loadError) && <CardContent>
      {state && <p className="text-sm text-muted-foreground">{state.enabled
        ? `Since ${formatTimestamp(state.enabledAt, 'date')}. ${state.recoveryCodes} of 10 recovery codes left.${state.required ? ' Your account has to use one.' : ''}`
        : state.required ? 'Your account has to use one. Set it up now, or MUM asks for it at your next sign-in.' : 'Asks for a code from your phone when you sign in, so a stolen password isn’t enough.'}</p>}
      {state?.enabled && newCodesButton('mt-3 sm:hidden')}
      {loadError && <SettingNotice notice={{ text: 'Could not read your authenticator app.', error: true }} onRetry={() => void load()} />}
    </CardContent>}
    {settingUp && state && <AuthenticatorSetupDialog confirmWith={state.confirmWith} onTurnedOn={() => void load()} onClose={() => { setSettingUp(false); void load(); }} />}
    {newCodes && <AuthenticatorSetupDialog codes={newCodes} onClose={() => { setNewCodes(null); }} />}
    <ConfirmAction open={asking !== null} onOpenChange={(open) => { if (!open) setAsking(null); }} destructive={turningOff}
      title={turningOff ? 'Turn off the authenticator app?' : 'Make new recovery codes?'} confirmLabel={turningOff ? 'Turn off' : 'Make new codes'} busy={busy} confirmDisabled={code.trim().length < 6} onConfirm={() => void send()}>
      <p>{turningOff && state?.required ? 'Your account has to use one, so this signs you out everywhere and you set it up again when you sign in. Do this to move to a new phone.' : turningOff ? 'Signing in will only need your password or media server login again. Your recovery codes stop working.' : 'The ones you saved before stop working.'}</p>
      <form className="space-y-2" onSubmit={(event) => { event.preventDefault(); if (code.trim().length >= 6) void send(); }}>
        <Label htmlFor="authenticator-code" className="text-foreground">6-digit code or a recovery code</Label>
        <Input id="authenticator-code" className="text-foreground" autoFocus autoComplete="one-time-code" autoCapitalize="none" spellCheck={false} maxLength={16} value={code} readOnly={busy} onChange={(event) => setCode(event.target.value)} />
      </form>
      {problem && <p role="alert" className="text-destructive">{problem}</p>}
    </ConfirmAction>
  </Card>;
}
