import { useCallback, useEffect, useRef, useState } from 'react';
import { checkApproval, phoneAddress, startApproval } from '../lib/signInApproval';

export type PhoneApproval =
  | { phase: 'off' }
  | { phase: 'waiting'; id: string; address: string }
  | { phase: 'opened'; id: string; address: string; number: number; endsAt: number }
  | { phase: 'expired' }
  | { phase: 'stopped' }
  | { phase: 'signed_in' };

/**
 * The computer's side of approving on a phone: asks when it is offered, then
 * checks every two seconds. It is off when a phone can't be asked, and the
 * code is then the only way.
 */
export function useSignInApproval(offered: boolean, onSignedIn: (accessToken: string) => void): { approval: PhoneApproval; askAgain: () => void } {
  const [approval, setApproval] = useState<PhoneApproval>({ phase: 'off' });
  const [round, setRound] = useState(0);
  const signedIn = useRef(onSignedIn);
  signedIn.current = onSignedIn;

  useEffect(() => {
    if (!offered) { setApproval({ phase: 'off' }); return; }
    let live = true;
    let timer: number | undefined;
    const run = async () => {
      const started = await startApproval().catch(() => null);
      const address = started && phoneAddress(started.publicAddress, window.location.origin);
      if (!live) return;
      if (!started || !address) { setApproval({ phase: 'off' }); return; }
      const { id } = started;
      setApproval({ phase: 'waiting', id, address });
      const check = async () => {
        // A failed check is tried again; the request runs out by itself.
        const result = await checkApproval().catch(() => null);
        if (!live) return;
        switch (result?.status) {
          case 'signed_in': setApproval({ phase: 'signed_in' }); signedIn.current(result.accessToken); return;
          case 'stopped': case 'expired': setApproval({ phase: result.status }); return;
          case 'ended': setApproval({ phase: 'off' }); return;
          case 'waiting': setApproval({ phase: 'waiting', id, address }); break;
          case 'opened': setApproval({ phase: 'opened', id, address, number: result.number, endsAt: Date.now() + result.secondsLeft * 1000 }); break;
        }
        timer = window.setTimeout(() => void check(), 2000);
      };
      timer = window.setTimeout(() => void check(), 2000);
    };
    void run();
    return () => { live = false; window.clearTimeout(timer); };
  }, [offered, round]);

  return { approval, askAgain: useCallback(() => setRound((n) => n + 1), []) };
}
