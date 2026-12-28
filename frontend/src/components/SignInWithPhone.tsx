import type { ReactNode } from 'react';
import type { PhoneApproval } from '../hooks/useSignInApproval';
import { useNow } from '../hooks/useNow';
import { APPROVE_PATH, phoneAddressNote } from '../lib/signInApproval';
import { Button } from './ui/button';
import { QrCode } from './ui/qr-code';

const timeLeft = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;

/** The number to pick on the phone, and how long it can still be picked. */
export function ApprovalNumber({ number, endsAt, compact }: { number: number; endsAt: number; compact?: boolean }) {
  const now = useNow(true);
  return (
    <div className="space-y-3 text-center">
      <p className={compact ? 'text-5xl font-semibold tabular-nums' : 'text-7xl font-semibold tabular-nums'}>{number}</p>
      <p className="text-sm text-muted-foreground">{compact ? 'Pick this number on your phone. ' : 'Waiting for your phone. '}This runs out in {timeLeft(Math.max(0, Math.round((endsAt - now) / 1000)))}.</p>
    </div>
  );
}

/** Beside the 6-digit code: the QR code to scan, or the number once the phone opened it. */
export function SignInWithPhone({ approval, onAskAgain }: { approval: PhoneApproval; onAskAgain: () => void }) {
  let content: ReactNode = null;
  if (approval.phase === 'waiting') content = <>
    <QrCode text={`${approval.address}${APPROVE_PATH}#${approval.id}`} label="QR code to approve this sign-in with your phone" className="mx-auto size-40" />
    <p className="text-center text-sm text-muted-foreground">Scan this with your phone’s camera. {phoneAddressNote(approval.address)}</p>
  </>;
  if (approval.phase === 'opened') content = <ApprovalNumber number={approval.number} endsAt={approval.endsAt} compact />;
  if (approval.phase === 'expired') content = <>
    <p className="text-sm text-muted-foreground">The QR code has run out.</p>
    <Button type="button" variant="outline" className="w-full" onClick={onAskAgain}>Show a new QR code</Button>
  </>;
  return <div className="space-y-3"><p className="text-sm leading-none font-medium">Approve with your phone</p>{content}</div>;
}
