import type { CSSProperties, ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faArrowRight, faCheck, faDownload, faFilm, faFolder, faHouse, faSliders, faTriangleExclamation, faTv, faUser, type IconDefinition } from '@fortawesome/free-solid-svg-icons';
import { Button } from '../ui/button';
import { cn } from '@/lib/utils';
import { Badge } from '@/components/common/Badge';
import { ServerBadge } from './PersonServers';
import { ServerAccessCard } from './ServerAccessCard';
import { AccountAvatar, AccountChips } from './AccountChips';
import type { EditReceipt } from '../../lib/editOperations';
import { requestStatus, resultRows, resultSummary, type ResultTone } from '../../lib/editReview';
import type { ReviewChange, ReviewedEdit, ReviewedEditResult } from '../../lib/reviewedEdits';
import type { LibraryChip } from '../../lib/libraryChanges';

/** A selected account as the review and results show it. */
export type ReviewPerson = { uuid: string; name: string; avatarUrl: string | null; mum: boolean; serviceType: string; serverId: number | null; serverName: string };

const toneClasses: Record<ResultTone, string> = {
  done: 'bg-status-success/15 text-status-success',
  same: 'bg-muted text-muted-foreground',
  warning: 'bg-status-warning/15 text-status-warning',
  failed: 'bg-destructive/15 text-destructive',
  skipped: 'bg-muted text-muted-foreground',
};

const changeIcons: Record<string, IconDefinition> = {
  'Downloads': faDownload, 'Live TV': faTv, 'Plex Home': faHouse, '4K transcoding': faFilm, 'Library access': faFolder,
};

const Pill = ({ tone, children }: { tone: ResultTone | 'new'; children: ReactNode }) => (
  <span className={cn('inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs font-semibold', tone === 'new' ? 'bg-primary/20 text-primary' : toneClasses[tone])}>{children}</span>
);



const libraryTones: Record<LibraryChip['tone'], ResultTone> = { added: 'done', removed: 'failed', kept: 'same' };
const libraryTitles: Record<LibraryChip['tone'], string> = { added: 'Given', removed: 'Taken away', kept: 'Kept' };

// A library change lists the server's libraries: green ones are given, red
// ones taken away, grey ones kept. "· 2" means only that many of the accounts.
function LibraryChange({ change }: { change: ReviewChange }) {
  return (
    <div className="space-y-2 rounded-md border bg-surface px-3 py-2.5">
      <div className="flex flex-wrap items-center gap-3">
        <FontAwesomeIcon icon={changeIcons[change.label] ?? faSliders} className="size-4 text-primary" />
        <span className="font-semibold">{change.label}</span>
        <span className="ml-auto text-xs text-muted-foreground">{change.to}</span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {change.libraries!.map(library => (
          <span key={library.name} title={`${libraryTitles[library.tone]}${library.count ? ` for ${library.count} of the accounts` : ''}`}>
            <Pill tone={libraryTones[library.tone]}>
              <span className={library.tone === 'removed' ? 'line-through' : undefined}>{library.tone === 'added' ? '+ ' : library.tone === 'removed' ? '− ' : ''}{library.name}</span>
              {library.count !== undefined && <span className="font-medium opacity-75">· {library.count}</span>}
            </Pill>
          </span>
        ))}
        {change.notShared ? <span className="text-xs text-muted-foreground">{change.notShared} not shared</span> : null}
      </div>
      {change.note && <p className="text-sm text-muted-foreground">{change.note}</p>}
    </div>
  );
}

function ChangeRow({ change }: { change: ReviewChange }) {
  if (change.libraries) return <LibraryChange change={change} />;
  return (
    <div className="flex flex-wrap items-center gap-3 rounded-md border bg-surface px-3 py-2.5">
      <FontAwesomeIcon icon={changeIcons[change.label] ?? faSliders} className="size-4 text-primary" />
      <span className="font-semibold">{change.label}</span>
      <span className="ml-auto flex flex-wrap items-center justify-end gap-2">
        {change.from !== undefined && <><Pill tone="same">{change.from}</Pill><FontAwesomeIcon icon={faArrowRight} className="size-3 text-muted-foreground" aria-label="to" /></>}
        {change.chips?.map(chip => <Pill key={chip} tone="new">{chip}</Pill>)}
        {change.chips ? <span className="text-xs text-muted-foreground">{change.to}</span> : <Pill tone="new">{change.to}</Pill>}
      </span>
    </div>
  );
}

// Accounts on several servers are listed under their server, and MUM accounts
// apart, so it is clear where each change happens.
function GroupedPeople({ people }: { people: ReviewPerson[] }) {
  const groups: { key: string; label: string; serverId: number | null; serviceType: string; people: ReviewPerson[] }[] = [];
  for (const person of people) {
    const key = person.mum ? 'mum' : person.serverId !== null ? `server-${person.serverId}` : 'accounts';
    let group = groups.find(item => item.key === key);
    if (!group) groups.push(group = { key, label: person.mum ? 'MUM accounts' : person.serverId !== null ? person.serverName : 'Accounts', serverId: person.serverId, serviceType: person.serviceType, people: [] });
    group.people.push(person);
  }
  return <div className="space-y-3">
    {groups.map(group => <div key={group.key} className="space-y-2">
      {group.serverId !== null
        ? <ServerBadge server={{ service_type: group.serviceType, server_id: group.serverId }} label={group.label} />
        : <Badge color="bg-primary" icon={faUser} hover={false}>{group.label}</Badge>}
      <AccountChips accounts={group.people} />
    </div>)}
  </div>;
}

/** The banner above the results. */
export function ResultBanner({ results }: { results: ReviewedEditResult[] }) {
  const summary = resultSummary(results);
  const done = summary.tone === 'done';
  return (
    <div role="status" className={cn('flex items-center gap-3 rounded-lg border px-4 py-3', done ? 'border-status-success/30 bg-status-success/10' : 'border-status-warning/30 bg-status-warning/10')}>
      <span className={cn('flex size-10 shrink-0 items-center justify-center rounded-full', done ? 'bg-status-success/20 text-status-success' : 'bg-status-warning/20 text-status-warning')}>
        <FontAwesomeIcon icon={done ? faCheck : faTriangleExclamation} />
      </span>
      <div>
        <p className="font-semibold">{summary.title}</p>
        <p className="text-sm text-muted-foreground">{summary.text}</p>
      </div>
    </div>
  );
}

/** One change in a card, with its accounts and, after Apply, its result. */
export type ReviewCardItem = {
  key: string;
  request: ReviewedEdit;
  people: ReviewPerson[];
  description: string;
  result?: ReviewedEditResult;
  onCheckAgain?: (receipt: EditReceipt) => void;
};

const StatusPill = ({ status }: { status: { label: string; tone: ResultTone } }) => (
  <Pill tone={status.tone}>{status.tone === 'done' && <FontAwesomeIcon icon={faCheck} />}{status.label}</Pill>
);

function WhoRow({ request, people }: { request: ReviewedEdit; people: ReviewPerson[] }) {
  return (
    <div className="flex flex-wrap items-start gap-3">
      <span className="pt-1 text-xs text-muted-foreground">Who</span>
      <div className="min-w-0 flex-1">{request.server ? <AccountChips accounts={people} /> : <GroupedPeople people={people} />}</div>
    </div>
  );
}

// One change's part of a card. In a card with several changes, each change
// names itself and, after Apply, carries its own status.
// With the accounts listed once for the whole card, a change lists only the
// accounts that need a look.
function ReviewSection({ item, showWho, showStatus, checking }: { item: ReviewCardItem; showWho: boolean; showStatus: boolean; checking: boolean }) {
  const { request, people, description, result, onCheckAgain } = item;
  const where = request.server?.name ?? '';
  const person = (uuid: string) => people.find(entry => entry.uuid === uuid);
  if (!result) {
    return <div className="space-y-3">
      {request.changes?.length ? request.changes.map(change => <ChangeRow key={change.label} change={change} />) : <p className="text-sm text-muted-foreground">{description}</p>}
      {request.changes?.length && description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
      {showWho && <WhoRow request={request} people={people} />}
    </div>;
  }
  const rows = resultRows(result, uuid => where || person(uuid)?.serverName || '').map(({ uuid, result: outcome }) => ({ uuid, person: person(uuid), outcome }));
  const attention = rows.filter(entry => entry.outcome.tone !== 'done' && entry.outcome.tone !== 'same');
  const fine = rows.filter(entry => entry.outcome.tone === 'done' || entry.outcome.tone === 'same');
  return <div className="space-y-1">
    {showStatus && (
      <div className="flex flex-wrap items-center gap-3 rounded-md border bg-surface px-3 py-2.5">
        <FontAwesomeIcon icon={changeIcons[request.changes?.[0]?.label ?? request.label] ?? faSliders} className="size-4 text-primary" />
        <span className="font-semibold">{request.changes?.map(change => `${change.label}: ${change.to}`).join(' · ') || request.label}</span>
        <span className="ml-auto"><StatusPill status={requestStatus(result, where)} /></span>
      </div>
    )}
    {result.status === 'not_started' && <p className="text-sm text-muted-foreground">Not sent, because an earlier change needs a look first.</p>}
    {result.message && <p className="text-sm text-muted-foreground">{result.message}</p>}
    {attention.map(({ uuid, person: who, outcome }) => (
      <div key={uuid} className="flex flex-wrap items-start gap-3 border-b border-border/60 py-2 last:border-b-0">
        {who && <AccountAvatar account={who} />}
        <div className="min-w-0 flex-1 space-y-1">
          <p className="font-medium">{who?.name ?? 'Account'}</p>
          {outcome.sentence && <p className="text-sm text-muted-foreground">{outcome.sentence}</p>}
        </div>
        {outcome.tone === 'warning' && onCheckAgain && result.receipt
          ? <Button type="button" variant="outline" size="sm" disabled={checking} onClick={() => onCheckAgain(result.receipt!)}>Check again</Button>
          : <Pill tone={outcome.tone}>{outcome.word}</Pill>}
      </div>
    ))}
    {showWho && fine.length > 0 && (
      <div className="flex flex-wrap items-center gap-3 py-1">
        <span className="flex -space-x-2">{fine.slice(0, 3).map(({ uuid, person: who }) => who && <span key={uuid} className="rounded-full ring-2 ring-background"><AccountAvatar account={who} /></span>)}</span>
        <span className="text-sm text-muted-foreground">{fine.length === 1 ? fine[0].person?.name ?? '1 account' : `${fine.slice(0, 2).map(entry => entry.person?.name ?? 'Account').join(', ')}${fine.length > 2 ? ` and ${fine.length - 2} more` : ''}`}</span>
        <span className="ml-auto text-sm text-status-success">{fine.every(entry => entry.outcome.tone === 'same') ? 'Already set' : 'Changed'}</span>
      </div>
    )}
  </div>;
}

const sameAccounts = (items: ReviewCardItem[]) => {
  const key = (item: ReviewCardItem) => item.people.map(person => person.uuid).sort().join(',');
  return items.every(item => key(item) === key(items[0]));
};

/**
 * The changes on one server, or one change that spans servers: what changes
 * and who. With results, each account's outcome in plain words; accounts that
 * need a look get their own row.
 */
export function EditReviewCard({ items, checking = false, styleOf }: { items: ReviewCardItem[]; checking?: boolean; styleOf?: (server: { id: number; serviceType: string }) => CSSProperties | undefined }) {
  const [first] = items;
  const several = items.length > 1;
  const reviewing = items.every(item => !item.result);
  // Accounts are listed once under all the changes when every change covers
  // the same accounts.
  const sharedWho = several && sameAccounts(items);
  const statuses = items.flatMap(item => item.result ? [requestStatus(item.result, item.request.server?.name ?? '')] : []);
  const cardStatus = !several ? statuses[0] : statuses.length === items.length && statuses.every(status => status.tone === 'done') ? statuses[0] : undefined;
  const aside = cardStatus ? <StatusPill status={cardStatus} /> : null;
  // The total stays in the header; one account is already named under Who.
  const accountCount = new Set(items.flatMap(item => item.people.map(person => person.uuid))).size;
  const accountTotal = accountCount > 1 ? <span className="text-xs text-muted-foreground">{accountCount} accounts</span> : null;
  const body = <>
    {items.map((item, index) => (
      <div key={item.key} className={cn(index > 0 && (reviewing || sharedWho ? 'pt-1' : 'border-t border-border/60 pt-3'))}>
        <ReviewSection item={item} showWho={!sharedWho} showStatus={several} checking={checking} />
      </div>
    ))}
    {sharedWho && <WhoRow request={first.request} people={first.people} />}
  </>;

  if (first.request.server) {
    const server = first.request.server;
    const subtitle = !several && first.result ? first.request.changes?.map(change => `${change.label}: ${change.to}`).join(' · ') || first.request.label : undefined;
    return (
      <ServerAccessCard style={styleOf?.(server)} serviceType={server.serviceType} serverName={server.name} subtitle={subtitle} accounts={[]} changed={false} aside={aside ?? accountTotal}>
        {body}
      </ServerAccessCard>
    );
  }
  return (
    <div className="rounded-md border bg-background/60">
      <div className="flex items-center justify-between gap-3 px-4 py-3">
        <div className="min-w-0">
          <p className="font-semibold leading-tight">{first.request.label}</p>
          <p className="text-xs text-muted-foreground">{first.people.length === 1 ? '1 account' : `${first.people.length} accounts`}</p>
        </div>
        {aside}
      </div>
      <div className="space-y-3 rounded-b-md border-t bg-background/80 px-4 py-3">{body}</div>
    </div>
  );
}
