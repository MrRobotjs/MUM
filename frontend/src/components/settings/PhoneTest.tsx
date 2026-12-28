import { useEffect, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCircleCheck, faMobileScreen } from '@fortawesome/free-solid-svg-icons';
import { useAlerts } from '../../contexts';
import { PHONE_TEST_PATH, phoneAddress, phoneTestReached, startPhoneTest } from '../../lib/signInApproval';
import { Button } from '../ui/button';
import { QrCode } from '../ui/qr-code';
import { Spinner } from '../ui/spinner';

/** Shows a QR code and says when a phone opened it. The address goes to nobody else. */
export function PhoneTest({ savedAddress }: { savedAddress: string }) {
  const { error: showError } = useAlerts();
  const [test, setTest] = useState<{ id: string; address: string } | null>(null);
  const [state, setState] = useState<'waiting' | 'reached' | 'ended'>('waiting');
  const [starting, setStarting] = useState(false);
  const address = phoneAddress(savedAddress, window.location.origin);

  useEffect(() => {
    if (!test || state !== 'waiting') return;
    let live = true;
    const timer = window.setInterval(() => {
      phoneTestReached(test.id).then((reached) => { if (live && reached) setState('reached'); }, () => { if (live) setState('ended'); });
    }, 2000);
    return () => { live = false; window.clearInterval(timer); };
  }, [test, state]);
  // Another address needs another test.
  useEffect(() => { setTest(null); }, [savedAddress]);

  const start = async () => {
    setStarting(true);
    try {
      const { id, publicAddress } = await startPhoneTest();
      const reachable = phoneAddress(publicAddress, window.location.origin);
      if (reachable) { setTest({ id, address: reachable }); setState('waiting'); }
    } catch (error) {
      showError(`Couldn’t start the test: ${(error as Error).message}`);
    } finally {
      setStarting(false);
    }
  };

  return (
    <div className="space-y-3 rounded-lg border p-4">
      <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
        {test && state !== 'ended' && <QrCode text={`${test.address}${PHONE_TEST_PATH}#${test.id}`} label="QR code to test with your phone" className="size-36 shrink-0 self-center" />}
        <div className="min-w-0 space-y-2">
          <p className="text-sm font-medium">Test with your phone</p>
          {!address ? <p className="text-xs text-muted-foreground">Phones can’t open MUM at this address. Set a Public Address, or open MUM at this computer’s network address.</p>
            : !test || state === 'ended' ? <>
              <p className="text-xs text-muted-foreground">{state === 'ended' && test ? 'The test has run out.' : <>Checks that a phone can open <span className="wrap-anywhere text-foreground">{address}</span>.</>}</p>
              <Button type="button" variant="outline" size="sm" disabled={starting} onClick={() => void start()}><FontAwesomeIcon icon={faMobileScreen} />{state === 'ended' && test ? 'Test again' : 'Show a QR code'}</Button>
            </> : <>
              <p className="text-xs text-muted-foreground">Scan this. To check it works away from home, turn off Wi-Fi on your phone first.</p>
              {state === 'reached'
                ? <p role="status" className="flex items-center gap-2 text-sm font-medium text-green-600 dark:text-green-400"><FontAwesomeIcon icon={faCircleCheck} aria-hidden="true" />Your phone reached MUM</p>
                : <p role="status" className="flex items-center gap-2 text-xs text-muted-foreground"><Spinner className="size-3.5" />Waiting for your phone…</p>}
            </>}
        </div>
      </div>
    </div>
  );
}
