import { useEffect, useRef, useState } from 'react';
import { codeProblem, errorCode, setUpAtSignIn, turnOnAtSignIn, type AuthenticatorSetup } from '../lib/authenticator';
import { Alert, AlertDescription } from './ui/alert';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Label } from './ui/label';
import { Spinner } from './ui/spinner';
import { RecoveryCodes, ScanWithAuthenticator } from './users/AuthenticatorSteps';

/**
 * Between the login and MUM, for someone who has to use an authenticator app
 * and has none: their MUM password if they signed in another way, then scan,
 * enter the first code and save the recovery codes. They are signed in once the
 * code is right; onSignedIn waits for the codes to be saved.
 */
export function SetUpAtSignIn({ onTurnedOn, onSignedIn, onEnded, onBack }: { onTurnedOn: () => void; onSignedIn: (accessToken: string) => Promise<void>; onEnded: (message: string) => void; onBack: () => void }) {
  const [setup, setSetup] = useState<AuthenticatorSetup | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [code, setCode] = useState('');
  const [asksPassword, setAsksPassword] = useState(false);
  const [password, setPassword] = useState('');
  const [done, setDone] = useState<{ accessToken: string; codes: string[] } | null>(null);
  const [saved, setSaved] = useState(false);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const live = useRef(true), sending = useRef(false), ended = useRef(onEnded);
  ended.current = onEnded;
  useEffect(() => { live.current = true; return () => { live.current = false; }; }, []);

  useEffect(() => {
    let current = true;
    setProblem('');
    setUpAtSignIn().then((value) => { if (current) setSetup(value); }, (error) => {
      if (!current) return;
      if (errorCode(error) === 'CODE_CHECK_ENDED') ended.current('This sign-in has expired. Sign in again.');
      else if (errorCode(error) === 'PASSWORD_NEEDED') setAsksPassword(true);
      else setProblem(codeProblem(error));
    });
    return () => { current = false; };
  }, [attempt]);

  const run = async (work: () => Promise<void>) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setProblem('');
    try { await work(); } catch (error) {
      if (!live.current) return;
      if (errorCode(error) === 'CODE_CHECK_ENDED') { onEnded('This sign-in has expired. Sign in again.'); return; }
      setCode('');
      setProblem(codeProblem(error));
    } finally { sending.current = false; if (live.current) setBusy(false); }
  };
  const turnOn = (value: string) => run(async () => {
    const result = await turnOnAtSignIn(value);
    if (live.current) { setDone(result); onTurnedOn(); }
  });

  const confirm = () => run(async () => {
    try {
      const value = await setUpAtSignIn(password);
      if (live.current) setSetup(value);
    } finally { if (live.current) setPassword(''); }
  });

  const alert = problem && <Alert variant="destructive"><AlertDescription>{problem}</AlertDescription></Alert>;
  const spinner = busy ? <Spinner className="mr-2 h-4 w-4" /> : null;
  if (done) return <div className="space-y-6">
    <RecoveryCodes codes={done.codes} saved={saved} onSaved={setSaved} />
    {alert}
    <Button type="button" className="h-12 w-full text-lg" disabled={!saved || busy} onClick={() => void run(() => onSignedIn(done.accessToken))}>{spinner}Done</Button>
  </div>;
  const back = <div className="text-center"><Button type="button" variant="link" className="h-auto p-0" disabled={busy} onClick={onBack}>Back to sign in</Button></div>;
  if (asksPassword && !setup) return <form className="space-y-6" onSubmit={(event) => { event.preventDefault(); if (password) void confirm(); }}>
    <div className="space-y-2">
      <Label htmlFor="set-up-password">First, enter your MUM password</Label>
      <Input id="set-up-password" type="password" autoFocus autoComplete="current-password" maxLength={1024} className="h-12" value={password} readOnly={busy} onChange={(event) => setPassword(event.target.value)} />
      <p className="text-xs text-muted-foreground">So nobody who only has your media server login can add their own phone. Forgot it? Whoever runs MUM can set a new one.</p>
    </div>
    {alert}
    <Button type="submit" className="h-12 w-full text-lg" disabled={busy || !password}>{spinner}Continue</Button>
    {back}
  </form>;
  return <form className="space-y-6" onSubmit={(event) => { event.preventDefault(); if (code.length === 6) void turnOn(code); }}>
    {setup ? <ScanWithAuthenticator setup={setup} code={code} busy={busy} onCode={setCode} onFull={(value) => void turnOn(value)} />
      : !problem && <div className="grid place-items-center py-12"><Spinner className="size-6" /></div>}
    {alert}
    {setup ? <Button type="submit" className="h-12 w-full text-lg" disabled={busy || code.length < 6}>{spinner}Continue</Button>
      : problem && <Button type="button" variant="outline" className="w-full" onClick={() => setAttempt((n) => n + 1)}>Try again</Button>}
    {back}
  </form>;
}
