import { useEffect, useState, type ReactNode } from 'react';
import { useLocation, useNavigate } from '@tanstack/react-router';
import { faCircleCheck, faClock, faRightToBracket } from '@fortawesome/free-solid-svg-icons';
import { SignInOutcome, SignInQuestion } from '../components/SignInQuestion';
import { Button } from '../components/ui/button';
import { Card, CardContent } from '../components/ui/card';
import { Spinner } from '../components/ui/spinner';
import { useAuth } from '../contexts/AuthContext';
import { APPROVE_PATH, idFromHash, reportPhoneTest, waitingSignIns } from '../lib/signInApproval';
import { LOGIN_PATH } from '../router/routePaths';

const PhonePage = ({ children }: { children: ReactNode }) => (
  <main className="flex min-h-dvh items-center justify-center bg-muted/30 p-4">
    <Card className="w-full max-w-md rounded-2xl shadow-2xl"><CardContent>
      <p className="mb-5 text-center text-sm font-medium text-primary">Multimedia User Manager</p>
      {children}
    </CardContent></Card>
  </main>
);
const Loading = () => <div className="grid place-items-center py-16"><Spinner className="size-6" /></div>;

/** Opened by the QR code beside the 6-digit code. Without an id it asks about the newest sign-in that waits. */
export function ApproveSignInPage() {
  const { user, loading } = useAuth();
  const { hash } = useLocation();
  const navigate = useNavigate();
  const scanned = idFromHash(hash);
  const [newest, setNewest] = useState<string | null | undefined>();
  useEffect(() => {
    if (!user || scanned) return;
    let live = true;
    waitingSignIns().catch(() => []).then((ids) => { if (live) setNewest(ids[0] ?? null); });
    return () => { live = false; };
  }, [user, scanned]);

  const id = scanned ?? newest;
  if (loading) return <PhonePage><Loading /></PhonePage>;
  if (!user) return <PhonePage>
    <SignInOutcome icon={faRightToBracket} title="Sign in on this phone first" actions={<Button type="button" className="h-11" onClick={() => void navigate({ to: LOGIN_PATH, search: { next: scanned ? `${APPROVE_PATH}#${scanned}` : APPROVE_PATH } })}>Sign in</Button>}>
      You’re asked for the code from your authenticator app once. After that, this phone can approve.
    </SignInOutcome>
  </PhonePage>;
  if (id === undefined) return <PhonePage><Loading /></PhonePage>;
  if (id === null) return <PhonePage><SignInOutcome icon={faClock} title="Nothing to approve">No sign-in to your account is waiting.</SignInOutcome></PhonePage>;
  return <PhonePage><SignInQuestion key={id} id={id} /></PhonePage>;
}

/** Opened by Test with your phone in Network settings. Reaching it is the test. */
export function PhoneTestPage() {
  const { hash } = useLocation();
  const test = idFromHash(hash);
  useEffect(() => { if (test) void reportPhoneTest(test).catch(() => undefined); }, [test]);
  return <PhonePage><SignInOutcome icon={faCircleCheck} title="Your phone can reach MUM">Approving with your phone will work on this connection.</SignInOutcome></PhonePage>;
}
