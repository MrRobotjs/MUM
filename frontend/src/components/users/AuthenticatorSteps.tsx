import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCopy, faDownload, faMobileScreen } from '@fortawesome/free-solid-svg-icons';
import { useAlerts } from '../../contexts/AlertContext';
import type { AuthenticatorSetup } from '../../lib/authenticator';
import { codeInputClass } from '../SignInCode';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { QrCode } from '../ui/qr-code';

// The steps of setting up an authenticator app, in Account Settings and while
// signing in.

function useCopy() {
  const { success, error: showError } = useAlerts();
  // Browsers only let a page copy on an https address or this computer.
  if (typeof navigator === 'undefined' || !navigator.clipboard) return null;
  return async (text: string, done: string) => {
    try { await navigator.clipboard.writeText(text); success(done); } catch { showError('Your browser didn’t allow copying. Select the text instead.'); }
  };
}

/** The QR code and key for the app, and its first code. onFull is called with the sixth digit. */
export function ScanWithAuthenticator({ setup, code, busy, onCode, onFull }: { setup: AuthenticatorSetup; code: string; busy: boolean; onCode: (code: string) => void; onFull: (code: string) => void }) {
  const copy = useCopy();
  const change = (value: string) => {
    const digits = value.replace(/\D/g, '').slice(0, 6);
    onCode(digits);
    if (digits.length === 6) onFull(digits);
  };
  return <>
    <div className="flex flex-col gap-4 md:flex-row md:items-start">
      <QrCode text={setup.address} label="QR code to scan with your authenticator app" className="mx-auto size-44 shrink-0 md:mx-0" />
      <div className="min-w-0 flex-1 space-y-3 text-sm text-muted-foreground">
        <Button asChild variant="outline" className="w-full md:hidden"><a href={setup.address}><FontAwesomeIcon icon={faMobileScreen} />Open my authenticator app</a></Button>
        <p className="md:hidden">Codes on another device? Scan this with it, or type the key:</p>
        <p className="hidden md:block">Open your authenticator app, add an account and scan this.</p>
        <p className="hidden md:block">Can’t scan it? Type this key instead:</p>
        <p className="select-all rounded-md bg-muted px-3 py-2 font-mono text-foreground">{setup.secret.match(/.{4}/g)?.join(' ')}</p>
        {copy && <Button type="button" variant="link" className="h-auto p-0" onClick={() => void copy(setup.secret, 'Key copied.')}>Copy key</Button>}
      </div>
    </div>
    <div className="space-y-2">
      <Label htmlFor="authenticator-first-code">Then enter the 6-digit code it shows</Label>
      <Input id="authenticator-first-code" inputMode="numeric" autoComplete="one-time-code" placeholder="000000" className={codeInputClass} value={code} readOnly={busy} onChange={(event) => change(event.target.value)} />
    </div>
  </>;
}

/** The recovery codes, shown once, with a box to tick when they are saved. */
export function RecoveryCodes({ codes, saved, onSaved }: { codes: string[]; saved: boolean; onSaved: (saved: boolean) => void }) {
  const copy = useCopy();
  const download = () => {
    const link = document.createElement('a');
    link.href = URL.createObjectURL(new Blob([`Recovery codes for MUM (${window.location.host})\r\nEach works once.\r\n\r\n${codes.join('\r\n')}\r\n`], { type: 'text/plain' }));
    link.download = 'mum-recovery-codes.txt';
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  };
  return <>
    <p className="text-sm text-muted-foreground">If you lose your phone, one of these signs you in. Each works once. <strong className="text-foreground">MUM won’t show them again.</strong></p>
    <ul className="grid select-all grid-cols-2 gap-2 rounded-md bg-muted px-2 py-4 text-center font-mono whitespace-nowrap">{codes.map((code) => <li key={code}>{code}</li>)}</ul>
    <div className="flex flex-wrap gap-2">
      {copy && <Button type="button" variant="outline" onClick={() => void copy(codes.join('\n'), 'Recovery codes copied.')}><FontAwesomeIcon icon={faCopy} />Copy</Button>}
      <Button type="button" variant="outline" onClick={download}><FontAwesomeIcon icon={faDownload} />Download</Button>
    </div>
    <div className="flex items-center gap-2">
      <Checkbox id="recovery-codes-saved" checked={saved} onCheckedChange={(checked) => onSaved(checked === true)} />
      <Label htmlFor="recovery-codes-saved" className="font-normal">I saved these somewhere safe</Label>
    </div>
  </>;
}
