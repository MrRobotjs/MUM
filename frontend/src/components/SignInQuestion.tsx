import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCircleCheck, faCircleXmark, faClock, faDesktop, faLocationDot, faRightToBracket, faShieldHalved, faTriangleExclamation, faUser, faUserXmark, type IconDefinition } from '@fortawesome/free-solid-svg-icons';
import { useAuth } from '../contexts/AuthContext';
import { useAlerts } from '../contexts/AlertContext';
import { useAccountDisplay } from '../hooks/useAccountDisplay';
import { describeDevice, signOutOtherSessions } from '../lib/accountSessions';
import { errorCode } from '../lib/authenticator';
import { approveSignIn, openSignIn, signOutHere, stopSignIn, APPROVE_PATH, type SignInToApprove } from '../lib/signInApproval';
import { LOGIN_PATH } from '../router/routePaths';
import { Button } from './ui/button';
import { IconCircle } from './ui/icon-circle';
import { Spinner } from './ui/spinner';

type Step = 'loading' | 'question' | 'approved' | 'wrong' | 'not_me' | 'ended' | 'other_account' | 'needs_code' | 'failed';

const stepOf = (error: unknown): Step => ({ APPROVAL_ENDED: 'ended', APPROVAL_OTHER_ACCOUNT: 'other_account', APPROVAL_NEEDS_CODE: 'needs_code' } as const)[errorCode(error)] ?? 'failed';

/** A step with nothing left to pick: what happened and what to do next. */
export const SignInOutcome = ({ icon, tone, title, children, actions }: { icon: IconDefinition; tone?: 'default' | 'success' | 'destructive'; title: string; children: ReactNode; actions?: ReactNode }) => (
  <div className="flex flex-col items-center gap-4 py-2 text-center">
    <IconCircle icon={icon} tone={tone} className="size-14 text-2xl" />
    <div className="space-y-2">
      <h1 className="text-xl font-semibold">{title}</h1>
      <p className="text-sm text-muted-foreground">{children}</p>
    </div>
    {actions && <div className="flex w-full flex-col gap-2">{actions}</div>}
  </div>
);

const Fact = ({ icon, children, note }: { icon: IconDefinition; children: ReactNode; note?: string }) => (
  <li className="flex gap-3 px-3 py-2.5 text-sm">
    <FontAwesomeIcon icon={icon} aria-hidden="true" className="mt-0.5 w-4 text-muted-foreground" />
    <span className="min-w-0"><span className="font-medium wrap-anywhere">{children}</span>{note && <span className="block text-muted-foreground">{note}</span>}</span>
  </li>
);

/**
 * On a phone: who is signing in to your account, the three numbers to pick
 * from, and Not me. onAnswer is called when this phone answers, and onLeave
 * closes it before another page opens.
 */
export function SignInQuestion({ id, onAnswer, onLeave }: { id: string; onAnswer?: () => void; onLeave?: () => void }) {
  const { user } = useAuth();
  const { success, error: showError } = useAlerts();
  const { formatRelative } = useAccountDisplay();
  const navigate = useNavigate();
  const [step, setStep] = useState<Step>('loading');
  const [signIn, setSignIn] = useState<SignInToApprove | null>(null);
  const [busy, setBusy] = useState(false);
  const live = useRef(true);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    live.current = true;
    let current = true;
    setStep('loading');
    openSignIn(id).then((value) => { if (current) { setSignIn(value); setStep('question'); } }, (error) => { if (current) setStep(stepOf(error)); });
    return () => { current = false; live.current = false; };
  }, [id, attempt]);

  const send = async (work: () => Promise<Step>) => {
    if (busy) return;
    setBusy(true);
    onAnswer?.();
    try {
      const next = await work();
      if (live.current) setStep(next);
    } catch (error) {
      if (live.current) setStep(stepOf(error));
    } finally {
      if (live.current) setBusy(false);
    }
  };
  const pick = (number: number) => send(async () => (await approveSignIn(id, number)) ? 'approved' : 'wrong');
  const notMe = () => send(async () => {
    // It has ended either way; what matters now is the password.
    try { await stopSignIn(id); } catch (error) { if (errorCode(error) !== 'APPROVAL_ENDED') throw error; }
    return 'not_me';
  });
  const signInAgain = async () => {
    setBusy(true);
    await signOutHere().catch(() => undefined);
    onLeave?.();
    void navigate({ to: LOGIN_PATH, search: { next: `${APPROVE_PATH}#${id}` } });
  };
  const signOutOthers = async () => {
    setBusy(true);
    try {
      await signOutOtherSessions();
      success('Your other devices are signed out.');
    } catch (error) {
      showError(`Couldn’t sign the other devices out: ${(error as Error).message}`);
    } finally {
      if (live.current) setBusy(false);
    }
  };
  const device = signIn ? describeDevice(signIn.userAgent) : 'The computer';
  const notMeButton = <Button type="button" variant="outline" className="h-11 w-full text-destructive hover:text-destructive" disabled={busy} onClick={() => void notMe()}>Not me</Button>;

  switch (step) {
    case 'loading': return <div className="grid place-items-center py-16"><Spinner className="size-6" /></div>;
    case 'question': return signIn && (
      <div className="space-y-4">
        <h1 className="text-xl font-semibold">Is this you signing in?</h1>
        <ul className="divide-y rounded-lg border">
          <Fact icon={faUser} note="Your account">{user?.username}</Fact>
          <Fact icon={faDesktop}>{device}</Fact>
          {signIn.ip && <Fact icon={faLocationDot} note={signIn.sameNetwork ? 'Same network as this phone' : undefined}>{signIn.ip}</Fact>}
          <Fact icon={faClock}>{formatRelative(signIn.createdAt)}</Fact>
        </ul>
        <p className="text-sm font-medium">Pick the number on the other screen</p>
        <div className="grid grid-cols-3 gap-2">
          {signIn.numbers.map((number) => <Button key={number} type="button" variant="outline" className="h-16 text-2xl font-semibold tabular-nums" disabled={busy} onClick={() => void pick(number)}>{number}</Button>)}
        </div>
        {notMeButton}
      </div>
    );
    case 'approved': return <SignInOutcome icon={faCircleCheck} title="Approved">{device} is signed in.{onLeave ? '' : ' You can close this page.'}</SignInOutcome>;
    case 'wrong': return <SignInOutcome icon={faCircleXmark} tone="destructive" title="That wasn’t the number" actions={notMeButton}>Nothing was approved. If you’re the one signing in, start again on the computer.</SignInOutcome>;
    case 'not_me': return <SignInOutcome icon={faShieldHalved} tone="destructive" title="Sign-in stopped" actions={<>
      <Button type="button" className="h-11" onClick={() => { onLeave?.(); void navigate({ to: '/account', search: { tab: 'credentials' } }); }}>Change my password</Button>
      <Button type="button" variant="outline" className="h-11" disabled={busy} onClick={() => void signOutOthers()}>Sign out my other devices</Button>
    </>}>Someone knows your password or media server login. Change it now.</SignInOutcome>;
    case 'ended': return <SignInOutcome icon={faClock} title="This request has ended">It ran out or was answered already. Show a new QR code on the computer and scan that one.</SignInOutcome>;
    case 'other_account': return <SignInOutcome icon={faUserXmark} title="This phone uses another account" actions={<Button type="button" className="h-11" disabled={busy} onClick={() => void signInAgain()}>Switch account</Button>}>It’s signed in as {user?.username}. Sign in with the account you’re using on the computer.</SignInOutcome>;
    case 'needs_code': return <SignInOutcome icon={faRightToBracket} title="Sign in on this phone again" actions={<Button type="button" className="h-11" disabled={busy} onClick={() => void signInAgain()}>Sign in again</Button>}>This phone was signed in without entering a code itself. Enter one once, and it can approve.</SignInOutcome>;
    case 'failed': return <SignInOutcome icon={faTriangleExclamation} tone="destructive" title="That didn’t work" actions={<Button type="button" className="h-11" onClick={() => setAttempt((n) => n + 1)}>Try again</Button>}>MUM couldn’t be reached, or couldn’t save it.</SignInOutcome>;
  }
}
