import { cn, listNames } from '@/lib/utils';
import type { PersonLosingAccess } from '../../lib/lastServerAccounts';

export type LastServerAccountDecision = 'keep' | 'delete';

// Asked before deleting someone's last server account: keep their MUM account
// or delete it too. Nothing is chosen until the administrator picks.
export function LastServerAccountChoice({ people, value, onChange }: {
  people: readonly PersonLosingAccess[];
  value: LastServerAccountDecision | null;
  onChange: (value: LastServerAccountDecision) => void;
}) {
  if (people.length === 0) return null;
  return (
    <fieldset className="space-y-2">
      <legend className="mb-1 text-sm font-medium">
        {people.length === 1 ? `This is ${people[0].name || 'one person'}\u2019s last server account` : `${people.length} people lose their last server account`}
      </legend>
      <p className="mb-2 text-sm text-muted-foreground">
        {people.length === 1 ? 'What happens to their MUM account?' : `${listNames(people.map(person => person.name || 'Unnamed person'))}. What happens to their MUM accounts?`}
      </p>
      {([
        ['keep', 'Keep their MUM accounts', 'Their history and notes stay, and they show as having no server access.'],
        ['delete', 'Delete their MUM accounts too', 'They can no longer sign in.'],
      ] as const).map(([option, title, text]) => (
        <label key={option} className={cn('flex cursor-pointer items-start gap-3 rounded-lg border p-3', value === option ? (option === 'delete' ? 'border-destructive bg-destructive/10' : 'border-primary bg-primary/10') : 'border-border bg-surface')}>
          <input type="radio" name="last-server-account" value={option} checked={value === option} onChange={() => onChange(option)} className={cn('mt-0.5 size-4 shrink-0', option === 'delete' ? 'accent-destructive' : 'accent-primary')} />
          <span className="space-y-0.5">
            <span className="block text-sm font-semibold">{title}</span>
            <span className="block text-sm text-muted-foreground">{text}</span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}
