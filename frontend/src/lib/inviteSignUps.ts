export type InviteSignUp = {
  id: string; used_at: string | null; status?: string; accepted_invite: boolean; plex_review_available?: boolean;
  user_uuid?: string | null; username?: string | null; error_code?: string | null;
};

export type SignUpFilter = 'all' | 'completed' | 'unfinished' | 'review';

export const signUpFilters: { id: SignUpFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'completed', label: 'Completed' },
  { id: 'unfinished', label: 'Not finished' },
  { id: 'review', label: 'Needs review' },
];

/** How a sign-up went. review: there is something to look at behind it. */
export function signUpStatus(signUp: InviteSignUp): { label: string; tone: string; review: boolean } {
  if (signUp.accepted_invite) return { label: 'Completed', tone: 'text-emerald-600', review: Boolean(signUp.plex_review_available) };
  if (signUp.status === 'failed') return { label: 'Needs review', tone: 'text-destructive', review: true };
  if (signUp.status === 'cancelled') return { label: 'Cancelled', tone: 'text-muted-foreground', review: true };
  if (signUp.status === 'awaiting_payment') return { label: 'Waiting for payment', tone: 'text-amber-500', review: false };
  return { label: 'In progress', tone: 'text-amber-500', review: Boolean(signUp.plex_review_available) };
}

const group = (signUp: InviteSignUp): SignUpFilter => signUp.accepted_invite ? 'completed' : signUp.status === 'failed' ? 'review' : 'unfinished';

/** How many sign-ups each filter shows. */
export function countSignUps(signUps: InviteSignUp[]): Record<SignUpFilter, number> {
  const counts = { all: signUps.length, completed: 0, unfinished: 0, review: 0 };
  for (const signUp of signUps) counts[group(signUp)]++;
  return counts;
}

export function filterSignUps(signUps: InviteSignUp[], filter: SignUpFilter, search: string): InviteSignUp[] {
  const name = search.trim().toLowerCase();
  return signUps.filter((signUp) => (filter === 'all' || group(signUp) === filter) && (!name || (signUp.username ?? '').toLowerCase().includes(name)));
}
