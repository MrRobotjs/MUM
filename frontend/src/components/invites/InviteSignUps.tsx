import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { useAuth } from '../../contexts/AuthContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { countSignUps, filterSignUps, signUpFilters, signUpStatus, type InviteSignUp, type SignUpFilter } from '../../lib/inviteSignUps';
import { appLinks } from '../../router/appLinks';

/** Who signed up with an invite, and how each sign-up went. */
export function InviteSignUps({ signUps, onReview }: { signUps: InviteSignUp[]; onReview: (id: string) => void }) {
  const { hasPermission } = useAuth();
  const canSettle = hasPermission('settle_sign_ups'), canOpenUsers = hasPermission('view_users');
  const { formatTimestamp } = useAccountDisplay();
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<SignUpFilter>('all');
  if (signUps.length === 0) return <p className="text-sm text-muted-foreground">No sign-ups yet.</p>;
  const counts = countSignUps(signUps);
  const shown = filterSignUps(signUps, filter, search);
  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-2 sm:flex-row">
        <Input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Search by name" aria-label="Search sign-ups" className="sm:flex-1" />
        <Select value={filter} onValueChange={(value) => setFilter(value as SignUpFilter)}>
          <SelectTrigger className="w-full sm:w-48" aria-label="Show sign-ups"><SelectValue /></SelectTrigger>
          <SelectContent>{signUpFilters.map(({ id, label }) => <SelectItem key={id} value={id}>{label} ({counts[id]})</SelectItem>)}</SelectContent>
        </Select>
      </div>
      {shown.length === 0 ? <p role="status" className="text-sm text-muted-foreground">No sign-ups match.</p> : (
        <ul className="space-y-2">
          {shown.map((signUp) => {
            const status = signUpStatus(signUp);
            return (
              <li key={signUp.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-surface p-3">
                <div className="min-w-0 wrap-anywhere">
                  {signUp.user_uuid && canOpenUsers
                    ? <Link {...appLinks.user(signUp.user_uuid)} className="font-medium hover:underline">{signUp.username || 'Unnamed account'}</Link>
                    : <span className="font-medium">{signUp.username || (signUp.user_uuid ? 'Unnamed account' : 'No account yet')}</span>}
                  <div className="text-xs text-muted-foreground">{signUp.used_at ? formatTimestamp(signUp.used_at) : 'Date not recorded'}{signUp.error_code ? ` · ${signUp.error_code}` : ''}</div>
                </div>
                {status.review && canSettle
                  ? <Button variant="outline" size="sm" className={status.tone} onClick={() => onReview(signUp.id)}>{status.label}</Button>
                  : <span className={`text-sm ${status.tone}`}>{status.label}</span>}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
