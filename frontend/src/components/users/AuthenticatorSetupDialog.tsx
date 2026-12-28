import { useEffect, useRef, useState } from 'react';
import { faLifeRing, faShieldHalved } from '@fortawesome/free-solid-svg-icons';
import { codeProblem, errorCode, startAuthenticatorSetup, turnOnAuthenticator, type Authenticator, type AuthenticatorConfirmation, type AuthenticatorSetup } from '../../lib/authenticator';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Spinner } from '../ui/spinner';
import { cn } from '@/lib/utils';
import { RecoveryCodes, ScanWithAuthenticator } from './AuthenticatorSteps';
import { emptyServerLogin, LinkedServerLogin, serverVerification, useLinkedSignInServers } from './LinkedServerLogin';

const titles = ['First, confirm it’s you', 'Scan with your authenticator app', 'Save your recovery codes'];

/**
 * Setting up an authenticator app: confirming who it is, scanning the QR code
 * and entering the first code, then the recovery codes. With codes it only
 * shows those, after making new ones.
 */
export function AuthenticatorSetupDialog({ confirmWith = 'nothing', codes: madeCodes, onTurnedOn, onClose }: {
  confirmWith?: Authenticator['confirmWith']; codes?: string[]; onTurnedOn?: () => void; onClose: () => void;
}) {
  const [password, setPassword] = useState('');
  const [login, setLogin] = useState(emptyServerLogin);
  const servers = useLinkedSignInServers(!madeCodes && confirmWith === 'recent_sign_in');
  const [setup, setSetup] = useState<AuthenticatorSetup | null>(null);
  const [code, setCode] = useState('');
  const [codes, setCodes] = useState<string[] | null>(madeCodes ?? null);
  const [saved, setSaved] = useState(false);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const live = useRef(true), sending = useRef(false);
  useEffect(() => { live.current = true; return () => { live.current = false; }; }, []);
  const step = codes ? 3 : setup ? 2 : 1;

  const run = async (work: () => Promise<void>, failed: (error: unknown) => void) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setProblem('');
    try { await work(); } catch (error) { if (live.current) failed(error); } finally { sending.current = false; if (live.current) setBusy(false); }
  };
  const verification = serverVerification(servers, login);
  const confirmation: AuthenticatorConfirmation | null = confirmWith === 'password' ? (password ? { current_password: password } : null) : confirmWith === 'nothing' ? {} : verification ? { verification } : null;
  const begin = () => run(async () => {
    if (!confirmation) return;
    const value = await startAuthenticatorSetup(confirmation);
    if (live.current) { setPassword(''); setLogin(emptyServerLogin); setSetup(value); }
  }, (error) => setProblem(codeProblem(error)));
  const turnOn = (value: string) => run(async () => {
    const made = await turnOnAuthenticator(value);
    if (live.current) { setCodes(made); onTurnedOn?.(); }
  }, (error) => {
    setCode('');
    if (errorCode(error) === 'AUTHENTICATOR_SETUP_ENDED') setSetup(null);
    setProblem(codeProblem(error));
  });

  // The recovery codes are shown only once, so that step closes with Done.
  const close = () => { if (!busy && step !== 3) onClose(); };
  const footer = step === 1 ? [
    <Button key="cancel" type="button" variant="outline" disabled={busy} onClick={onClose}>Cancel</Button>,
    <Button key="next" type="submit" form="authenticator-confirm" disabled={busy || !confirmation}>{busy ? <Spinner className="h-4 w-4" /> : null}Continue</Button>,
  ] : step === 2 ? [
    <Button key="cancel" type="button" variant="outline" disabled={busy} onClick={onClose}>Cancel</Button>,
    <Button key="on" type="button" disabled={busy || code.length < 6} onClick={() => void turnOn(code)}>{busy ? <Spinner className="h-4 w-4" /> : null}Turn on</Button>,
  ] : <Button type="button" disabled={!saved} onClick={onClose}>Done</Button>;

  return <ResponsiveDialog open onOpenChange={(open) => { if (!open) close(); }} icon={step === 3 ? faLifeRing : faShieldHalved} title={titles[step - 1]} footer={footer} closeButton={step !== 3}
    description={step === 1 ? 'Setting this up signs out your other devices.' : undefined}>
    <div className="space-y-5">
      {!madeCodes && <div className="flex gap-2" role="img" aria-label={`Step ${step} of 3`}>{[1, 2, 3].map((n) => <span key={n} className={cn('h-1 flex-1 rounded-full', n <= step ? 'bg-primary' : 'bg-muted')} />)}</div>}
      {step === 1 && <form id="authenticator-confirm" className="space-y-4" onSubmit={(event) => { event.preventDefault(); void begin(); }}>
        {confirmWith === 'password' ? <div className="space-y-2">
          <Label htmlFor="authenticator-password">MUM password</Label>
          <Input id="authenticator-password" type="password" autoFocus autoComplete="current-password" maxLength={1024} value={password} disabled={busy} onChange={(event) => setPassword(event.target.value)} />
        </div>
          : confirmWith === 'nothing' ? <p className="text-sm text-muted-foreground">You signed in just now, so there’s nothing to enter.</p>
          : servers === null ? <p className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading your linked accounts…</p>
          : servers.length ? <>
            <p className="text-sm text-muted-foreground">You have no MUM password, so sign in to one of your linked media server accounts.</p>
            <LinkedServerLogin id="authenticator" servers={servers} value={login} onChange={setLogin} />
          </>
          : <p className="text-sm text-muted-foreground">Sign out and sign in again, then set this up within five minutes. That shows it’s you.</p>}
      </form>}
      {step === 2 && setup && <ScanWithAuthenticator setup={setup} code={code} busy={busy} onCode={setCode} onFull={(value) => void turnOn(value)} />}
      {step === 3 && codes && <RecoveryCodes codes={codes} saved={saved} onSaved={setSaved} />}
      {problem && <p role="alert" className="text-sm text-destructive">{problem}</p>}
    </div>
  </ResponsiveDialog>;
}
