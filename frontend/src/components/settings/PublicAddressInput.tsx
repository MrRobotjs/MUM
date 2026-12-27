import { useState } from 'react';
import { Input } from '../ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { publicAddressNotes, splitAddress, usualScheme, type AddressScheme } from '../../lib/publicAddress';

/**
 * The Public Address: people type only the domain or IP address, after an
 * http:// or https:// MUM picks. Choosing the other one keeps it, and a
 * pasted full address is taken apart.
 */
export function PublicAddressInput({ id, value, onChange }: { id: string; value: string; onChange: (address: string) => void }) {
  const { scheme, rest } = splitAddress(value);
  const [chosen, setChosen] = useState<AddressScheme | null>(scheme && scheme !== usualScheme(rest) ? scheme : null);
  const shown = scheme ?? chosen ?? 'https://';

  const type = (text: string) => {
    const typed = splitAddress(text);
    if (typed.scheme) setChosen(typed.scheme === usualScheme(typed.rest) ? null : typed.scheme);
    if (!typed.rest) {
      setChosen(null);
      onChange('');
      return;
    }
    onChange((typed.scheme ?? chosen ?? usualScheme(typed.rest)) + typed.rest);
  };
  const choose = (next: AddressScheme) => {
    setChosen(next);
    if (rest) onChange(next + rest);
  };

  return (
    <div className="space-y-2">
      <div className="flex">
        <Select value={shown} onValueChange={(next) => choose(next as AddressScheme)}>
          <SelectTrigger aria-label="http or https" className="shrink-0 rounded-r-none border-r-0 text-muted-foreground"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="https://">https://</SelectItem>
            <SelectItem value="http://">http://</SelectItem>
          </SelectContent>
        </Select>
        <Input id={id} type="text" inputMode="url" autoCapitalize="none" autoCorrect="off" spellCheck={false} className="rounded-l-none" value={rest} onChange={(e) => type(e.target.value)} placeholder="mum.example.com" />
      </div>
      {publicAddressNotes(value).map(note => <p key={note} className="text-xs text-amber-600 dark:text-amber-400">{note}</p>)}
    </div>
  );
}
