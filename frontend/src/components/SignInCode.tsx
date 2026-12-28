import { useEffect, useRef, useState, type FormEvent } from 'react';
import { codeProblem, enterSignInCode, errorCode } from '../lib/authenticator';
import { Alert, AlertDescription } from './ui/alert';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Label } from './ui/label';
import { Spinner } from './ui/spinner';

export const codeInputClass = 'h-12 text-center font-mono text-xl tracking-[0.3em] md:text-xl';

// SignInCode is the step after the password or media server login: the code of
// the authenticator app, or a recovery code. onEnded returns to the start when
// the sign-in ran out.
export function SignInCode({ recovery, onRecovery, onSignedIn, onEnded, onBack, onTyping }: {
  recovery: boolean; onRecovery: (recovery: boolean) => void; onSignedIn: (accessToken: string) => Promise<void>; onEnded: (message: string) => void; onBack: () => void;
  // Whether a code is being typed, so nothing takes its place meanwhile.
  onTyping?: (typing: boolean) => void;
}) {
  const [code, setCode] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const sending = useRef(false);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  useEffect(() => { setCode(''); setProblem(''); input.current?.focus(); }, [recovery]);

  const typing = code !== '';
  useEffect(() => { onTyping?.(typing); }, [typing, onTyping]);

  const send = async (value: string) => {
    if (sending.current || !value.trim()) return;
    sending.current = true;
    setBusy(true);
    setProblem('');
    try {
      const token = await enterSignInCode(value);
      if (mounted.current) await onSignedIn(token);
    } catch (error) {
      if (!mounted.current) return;
      if (errorCode(error) === 'CODE_CHECK_ENDED') { onEnded('This sign-in has expired. Sign in again.'); return; }
      setCode('');
      setProblem(codeProblem(error, recovery));
    } finally {
      sending.current = false;
      if (mounted.current) { setBusy(false); setTimeout(() => input.current?.focus()); }
    }
  };
  const change = (value: string) => {
    if (recovery) { setCode(value); return; }
    const digits = value.replace(/\D/g, '').slice(0, 6);
    setCode(digits);
    if (digits.length === 6) void send(digits);
  };

  return (
    <form className="space-y-6" onSubmit={(event: FormEvent) => { event.preventDefault(); void send(code); }}>
      <div className="space-y-2">
        <Label htmlFor="sign-in-code">{recovery ? 'Recovery code' : '6-digit code'}</Label>
        <Input key={recovery ? 'recovery' : 'app'} ref={input} id="sign-in-code" autoFocus value={code} readOnly={busy} onChange={(event) => change(event.target.value)}
          className={recovery ? 'h-12 text-center font-mono text-lg tracking-widest md:text-lg' : codeInputClass}
          {...(recovery ? { autoComplete: 'off', autoCapitalize: 'none', spellCheck: false, maxLength: 16, placeholder: 'xxxx-xxxx' } : { autoComplete: 'one-time-code', inputMode: 'numeric' as const, placeholder: '000000' })} />
      </div>
      {problem && <Alert variant="destructive"><AlertDescription>{problem}</AlertDescription></Alert>}
      <Button type="submit" className="h-12 w-full text-lg" disabled={busy || (recovery ? code.trim().length < 8 : code.length < 6)}>
        {busy ? <><Spinner className="mr-2 h-4 w-4" />Signing in...</> : 'Sign in'}
      </Button>
      {recovery && <p className="text-sm text-muted-foreground">No recovery codes left? The person who runs MUM can turn this off for you.</p>}
      <div className="flex flex-wrap justify-between gap-x-4 gap-y-2">
        <Button type="button" variant="link" className="h-auto p-0" disabled={busy} onClick={() => onRecovery(!recovery)}>{recovery ? 'Use my authenticator app' : 'Use a recovery code'}</Button>
        <Button type="button" variant="link" className="h-auto p-0" disabled={busy} onClick={onBack}>Back to sign in</Button>
      </div>
    </form>
  );
}
