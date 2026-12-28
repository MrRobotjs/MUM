import { useCallback, useEffect, useRef, useState } from 'react';
import { faMobileScreen } from '@fortawesome/free-solid-svg-icons';
import { useLocation } from '@tanstack/react-router';
import { useAuth } from '../../contexts/AuthContext';
import { useMediaQuery } from '../../store/mediaQueryStore';
import { APPROVE_PATH, waitingSignIns, watchSignIns } from '../../lib/signInApproval';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { SignInQuestion } from '../SignInQuestion';

/** On a phone or tablet with MUM open: asks about your own sign-in on a computer, without scanning. */
export function WaitingSignIns() {
  const { user } = useAuth();
  const { pathname } = useLocation();
  const touch = useMediaQuery('(pointer: coarse)');
  const uuid = touch && pathname !== APPROVE_PATH ? user?.uuid : undefined;
  const [asking, setAsking] = useState<string | null>(null);
  const seen = useRef(new Set<string>());

  const answered = useRef<string | null>(null);

  const look = useCallback(async () => {
    const waiting = await waitingSignIns().catch(() => null);
    if (!waiting) return;
    // Answered on another device or run out: nothing is left to ask. What
    // this phone answered stays open to say how it went.
    setAsking((current) => current && (waiting.includes(current) || answered.current === current)
      ? current : waiting.find((id) => !seen.current.has(id)) ?? null);
  }, []);
  useEffect(() => {
    if (!uuid) return;
    let live = true;
    const changed = () => { if (live && document.visibilityState === 'visible') void look(); };
    changed();
    const stop = watchSignIns(uuid, changed);
    document.addEventListener('visibilitychange', changed);
    return () => { live = false; stop(); document.removeEventListener('visibilitychange', changed); };
  }, [uuid, look]);

  if (!uuid || !asking) return null;
  const close = () => { seen.current.add(asking); setAsking(null); };
  return <ResponsiveDialog open icon={faMobileScreen} onOpenChange={(open) => { if (!open) close(); }} title="Approve a sign-in"><SignInQuestion key={asking} id={asking} onAnswer={() => { answered.current = asking; }} onLeave={close} /></ResponsiveDialog>;
}
