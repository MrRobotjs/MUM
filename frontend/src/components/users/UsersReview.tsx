import { useState, type ReactNode } from 'react';
import useSWR from 'swr';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faChevronRight, faCircleCheck, faLink, faListCheck, faRotateLeft, faTrash, faUserCheck, faXmark } from '@fortawesome/free-solid-svg-icons';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '../ui/collapsible';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Spinner } from '@/components/ui/spinner';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../ui/tabs';
import { ServerBadge } from './PersonServers';
import { useAuth } from '../../contexts/AuthContext';
import { useAlerts } from '../../contexts/AlertContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { dismissSuggestion, linkSuggested, readLinkSuggestions, restoreSuggestion, type LinkSuggestion } from '../../lib/linkSuggestions';
import { keepAccessReviews, readAccessReviews, restoreAccessReviews, type AccessReviewPerson } from '../../lib/serverAccessReview';
import { answerYourAccount, readYourAccounts, type YourAccount } from '../../lib/yourAccounts';
import { EditOperationsClient, editOutcomeMessage, runEditOperation } from '../../lib/editOperations';
import { cn } from '@/lib/utils';

// Everything on the Users page waiting for a decision, behind one Review
// button: server accounts that share an email with someone (Possible matches,
// for Link Accounts), accounts that are probably the owner's own (Your
// accounts, owner only) and people removed from every server (No server
// access, for Delete Users). Answers never hide an item for good: dismissed and kept items stay
// in a folded list where they can be restored or acted on later, and only
// waiting items count towards the button's badge.

type Tab = 'matches' | 'yours' | 'access';

const standingLabels: Record<YourAccount['standing'], string> = {
  owner: 'Owns this server',
  key: 'MUM connects with this account’s key',
  admin: 'Administrator',
};

/** The three review lists, shared by the button and the dialog. */
export function useUsersReview() {
  const { isOwner, hasPermission } = useAuth();
  const canLink = hasPermission('link_accounts'), canDelete = hasPermission('delete_users');
  const matches = useSWR(canLink ? 'users/link-suggestions' : null, readLinkSuggestions);
  const yours = useSWR(isOwner ? 'users/your-accounts' : null, readYourAccounts);
  const access = useSWR(canDelete ? 'users/without-server-access' : null, readAccessReviews);
  const waiting = {
    matches: (matches.data ?? []).filter(s => !s.dismissed).length,
    yours: isOwner ? (yours.data ?? []).filter(a => !a.dismissed).length : 0,
    access: (access.data ?? []).filter(p => !p.kept).length,
  };
  const refresh = () => Promise.all([canLink ? matches.mutate() : undefined, isOwner ? yours.mutate() : undefined, canDelete ? access.mutate() : undefined]);
  return { isOwner, canLink, canDelete, matches: matches.data ?? [], yours: yours.data ?? [], access: access.data ?? [], waiting, total: waiting.matches + waiting.yours + waiting.access, refresh };
}

/** The header button; its badge counts what is waiting. */
export function UsersReviewButton({ onOpen }: { onOpen: () => void }) {
  const { total } = useUsersReview();
  return (
    <Button variant="ghost" size="icon" className="relative" onClick={onOpen} title="Review"
      aria-label={total ? `Review: ${total} waiting` : 'Review'}>
      <FontAwesomeIcon icon={faListCheck} className={cn('h-4 w-4', total > 0 && 'text-primary')} />
      {total > 0 && (
        <Badge className="absolute -right-1 -top-1 flex h-5 min-w-5 items-center justify-center rounded-full px-1 text-xs">{total}</Badge>
      )}
    </Button>
  );
}

/** A folded list of answered items, so they can be revisited. */
function DismissedList({ label, count, children }: { label: string; count: number; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  if (count === 0) return null;
  return (
    <Collapsible open={open} onOpenChange={setOpen} className="mt-2 border-t border-border pt-2">
      <CollapsibleTrigger asChild>
        <Button variant="ghost" size="sm" className="text-muted-foreground">
          <FontAwesomeIcon icon={faChevronRight} className={cn('h-3 w-3 transition-transform', open && 'rotate-90')} />{label} ({count})
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent><ul className="divide-y divide-border opacity-80">{children}</ul></CollapsibleContent>
    </Collapsible>
  );
}

function Row({ title, detail, actions }: { title: ReactNode; detail: ReactNode; actions: ReactNode }) {
  return (
    <li className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0 space-y-1">
        <div className="flex flex-wrap items-center gap-2">{title}</div>
        <p className="truncate text-sm text-muted-foreground">{detail}</p>
      </div>
      <div className="flex shrink-0 gap-2">{actions}</div>
    </li>
  );
}

const Empty = ({ children }: { children: ReactNode }) => <p className="py-6 text-center text-sm text-muted-foreground">{children}</p>;

export function UsersReviewDialog({ onOpenChange, onChanged }: { onOpenChange: (open: boolean) => void; onChanged?: () => void }) {
  const review = useUsersReview();
  const { formatTimestamp } = useAccountDisplay();
  const { success, error } = useAlerts();
  const [busy, setBusy] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>(() =>
    review.waiting.matches ? 'matches' : review.waiting.yours ? 'yours' : review.waiting.access || !review.canLink ? 'access' : 'matches');

  const run = async (key: string, action: () => Promise<unknown>, done: string, failed: string) => {
    setBusy(key);
    try {
      await action();
      success(done);
      onChanged?.();
    } catch (err) {
      error(`${failed}: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      await review.refresh();
      setBusy(null);
    }
  };
  const spin = (key: string, icon: typeof faLink) => busy === key ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={icon} />;
  const named = (name: string, fallback: string) => name || fallback;

  const matchRow = (s: LinkSuggestion) => {
    const key = `m:${s.service}>${s.person}`;
    const who = named(s.personName, 'this person');
    return (
      <Row key={key}
        title={<><span className="truncate font-medium">{s.username || 'Unnamed account'}</span><ServerBadge server={{ service_type: s.serviceType, server_id: s.serverId }} label={s.server} /></>}
        detail={`Same email as ${who} · ${s.email}`}
        actions={<>
          {s.dismissed
            ? <Button size="sm" variant="outline" disabled={busy !== null} onClick={() => void run(key + 'r', () => restoreSuggestion(s), 'Suggestion restored.', 'Couldn’t restore')}>{spin(key + 'r', faRotateLeft)}Restore</Button>
            : <Button size="sm" variant="outline" disabled={busy !== null} aria-label={`Not ${who}`} onClick={() => void run(key, () => dismissSuggestion(s), 'Dismissed. You can restore it from Dismissed.', 'Couldn’t dismiss')}><FontAwesomeIcon icon={faXmark} />Not them</Button>}
          <Button size="sm" disabled={busy !== null} aria-label={`Link ${s.username || 'the account'} to ${who}`}
            onClick={() => void run(key, () => linkSuggested(s), `Linked ${s.username || 'the account'} on ${s.server} to ${who}.`, 'Couldn’t link')}>{spin(key, faLink)}Link to {who}</Button>
        </>} />
    );
  };

  const yourRow = (a: YourAccount) => {
    const key = `y:${a.service}`;
    const detail = [standingLabels[a.standing], a.holder ? `now on ${named(a.holderName, 'another MUM account')}` : 'not on any MUM account', a.email].filter(Boolean).join(' · ');
    return (
      <Row key={key}
        title={<>
          <span className="truncate font-medium">{a.username || 'Unnamed account'}</span>
          <ServerBadge server={{ service_type: a.serviceType, server_id: a.serverId }} label={a.server} />
          {a.verified && <span className="inline-flex items-center gap-1 text-xs text-status-success"><FontAwesomeIcon icon={faCircleCheck} />Your Plex account</span>}
        </>}
        detail={detail}
        actions={<>
          {a.dismissed
            ? <Button size="sm" variant="outline" disabled={busy !== null} onClick={() => void run(key + 'r', () => answerYourAccount(a, 'restore'), 'Restored.', 'Couldn’t restore')}>{spin(key + 'r', faRotateLeft)}Restore</Button>
            : <Button size="sm" variant="outline" disabled={busy !== null} onClick={() => void run(key + 'd', () => answerYourAccount(a, 'dismiss'), 'Dismissed. You can restore it from Dismissed.', 'Couldn’t dismiss')}><FontAwesomeIcon icon={faXmark} />Not me</Button>}
          <Button size="sm" variant={a.verified ? 'default' : 'outline'} disabled={busy !== null}
            onClick={() => void run(key, () => answerYourAccount(a, 'link'), `Linked ${a.username || 'the account'} on ${a.server} to you.`, 'Couldn’t link')}>{spin(key, faLink)}Link to me</Button>
        </>} />
    );
  };

  const accessRow = (p: AccessReviewPerson) => {
    const key = `a:${p.uuid}`;
    const who = named(p.name, 'this person');
    const remove = () => {
      if (!confirm(`Delete ${who}’s MUM account? They can no longer sign in. This can't be undone.`)) return;
      void run(key + 'x', async () => {
        const problem = editOutcomeMessage([await runEditOperation(new EditOperationsClient(), [p.uuid], { action: 'delete_users' })]);
        if (problem) throw new Error(problem);
      }, `Deleted ${who}’s MUM account.`, 'Not deleted');
    };
    return (
      <Row key={key}
        title={<span className="truncate font-medium">{p.name || 'Unnamed person'}</span>}
        detail={`Was on ${p.servers.join(', ') || 'a server'} · removed ${formatTimestamp(p.removed_at, 'date')}`}
        actions={<>
          {p.kept
            ? <Button size="sm" variant="outline" disabled={busy !== null} onClick={() => void run(key, () => restoreAccessReviews([p.uuid]), `${who} is waiting for a decision again.`, 'Couldn’t restore')}>{spin(key, faRotateLeft)}Restore</Button>
            : <Button size="sm" variant="outline" disabled={busy !== null} aria-label={`Keep ${who}`} onClick={() => void run(key, () => keepAccessReviews([p.uuid]), `Kept ${who}’s MUM account.`, 'Couldn’t keep')}>{spin(key, faUserCheck)}Keep</Button>}
          <Button size="sm" variant="destructive" disabled={busy !== null} aria-label={`Delete ${who}`} onClick={remove}><FontAwesomeIcon icon={faTrash} />Delete</Button>
        </>} />
    );
  };

  const split = <T,>(items: readonly T[], answered: (item: T) => boolean) => [items.filter(i => !answered(i)), items.filter(answered)] as const;
  const [matchesWaiting, matchesDismissed] = split(review.matches, s => s.dismissed);
  const [yoursWaiting, yoursDismissed] = split(review.yours, a => a.dismissed);
  const [accessWaiting, accessKept] = split(review.access, p => p.kept);
  const count = (n: number) => <span className="text-muted-foreground">{n}</span>;

  return (
    <ResponsiveDialog size="lg" open onOpenChange={onOpenChange}
      icon={faListCheck}
      title="Review"
      description="Decisions waiting on the Users page. Nothing changes until you choose."
      footer={<Button variant="outline" onClick={() => onOpenChange(false)}>Close</Button>}>
      <Tabs value={tab} onValueChange={next => setTab(next as Tab)} className="space-y-3">
        <TabsList className="max-w-full justify-start overflow-x-auto">
          {review.canLink && <TabsTrigger value="matches">Possible matches {count(review.waiting.matches)}</TabsTrigger>}
          {review.isOwner && <TabsTrigger value="yours">Your accounts {count(review.waiting.yours)}</TabsTrigger>}
          {review.canDelete && <TabsTrigger value="access">No server access {count(review.waiting.access)}</TabsTrigger>}
        </TabsList>
        <TabsContent value="matches">
          <p className="text-sm text-muted-foreground">Server accounts on an unused MUM account that share an email with someone. Linking moves the account, with its play history, to that person; signing in with it then signs in as them.</p>
          {matchesWaiting.length ? <ul className="divide-y divide-border">{matchesWaiting.map(matchRow)}</ul> : <Empty>No possible matches waiting.</Empty>}
          <DismissedList label="Dismissed" count={matchesDismissed.length}>{matchesDismissed.map(matchRow)}</DismissedList>
        </TabsContent>
        {review.isOwner && (
          <TabsContent value="yours">
            <p className="text-sm text-muted-foreground">Accounts that are probably yours: each server’s owner, the account MUM’s key belongs to, or its administrators where the service can’t tell. Linking one lets it sign in to MUM as you.</p>
            {yoursWaiting.length ? <ul className="divide-y divide-border">{yoursWaiting.map(yourRow)}</ul> : <Empty>No accounts waiting.</Empty>}
            <DismissedList label="Dismissed" count={yoursDismissed.length}>{yoursDismissed.map(yourRow)}</DismissedList>
          </TabsContent>
        )}
        <TabsContent value="access">
          <p className="text-sm text-muted-foreground">People removed from every server they were on. Keep a MUM account to hold on to its history and notes, or delete it.</p>
          {accessWaiting.length ? <ul className="divide-y divide-border">{accessWaiting.map(accessRow)}</ul> : <Empty>Nobody waiting.</Empty>}
          <DismissedList label="Kept" count={accessKept.length}>{accessKept.map(accessRow)}</DismissedList>
        </TabsContent>
      </Tabs>
    </ResponsiveDialog>
  );
}
