import { useEffect, useState, type ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faTrash, faTriangleExclamation, faCircleInfo, faClockRotateLeft, faClock, faFilter, faUsers, faUserSlash, faCheck } from '@fortawesome/free-solid-svg-icons';
import { readPurgeCandidates, purgeUsers, deletePeopleLeftWithoutAccess, lastPlayLabel, type PurgeCandidate } from '../../lib/purge';
import { peopleLosingLastServerAccount } from '../../lib/lastServerAccounts';
import { LastServerAccountChoice, type LastServerAccountDecision } from './LastServerAccountChoice';
import { EditOperationsClient, editOutcomeMessage } from '../../lib/editOperations';
import { readPlayHistory, startPlayHistoryImport, playHistoryNotice, type PlayHistoryStatus } from '../../lib/playHistory';
import { useServers } from '../../hooks/useServers';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { useAlerts } from '../../contexts/AlertContext';
import { Input } from '../ui/input';
import { Checkbox } from '../ui/checkbox';
import { Label } from '../ui/label';
import { Button } from '../ui/button';
import { Alert, AlertDescription, AlertTitle } from '../ui/alert';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Spinner } from '@/components/ui/spinner'
import { Badge as ServerBadge } from '@/components/common/Badge';
import { serverColorStyle } from '@/lib/serverColor';
import { getServiceIcon, getServicePalette } from '@/config/mediaServiceMetadata';
import { UserAvatar } from './UserAvatar';

// For each active Plex server whose play history has not been imported, a
// notice explaining why it matters, with its own import button. Preview is
// never blocked: someone who has run MUM for a long time may not need it.
const PlexHistoryNotices = ({ serverId }: { serverId?: number }) => {
  const { servers } = useServers({ serviceType: 'plex' });
  const { current: display } = useAccountDisplay();
  const { success, error } = useAlerts();
  const [statuses, setStatuses] = useState<Record<number, PlayHistoryStatus>>({});
  const [starting, setStarting] = useState<number | null>(null);
  const [run, setRun] = useState(0);
  const active = servers.filter(server => server.service_type.toLowerCase() === 'plex' && server.effective_active !== false && server.is_active && (serverId === undefined || server.id === serverId));
  const ids = active.map(server => server.id).join(',');

  useEffect(() => {
    if (!ids) return;
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = async () => {
      const results = await Promise.allSettled(ids.split(',').map(id => readPlayHistory(Number(id))));
      if (!live) return;
      const next: Record<number, PlayHistoryStatus> = {};
      for (const result of results) if (result.status === 'fulfilled') next[result.value.server_id] = result.value;
      setStatuses(next);
      if (Object.values(next).some(status => status.state === 'running')) timer = setTimeout(() => void load(), 2000);
    };
    void load();
    return () => { live = false; if (timer) clearTimeout(timer); };
  }, [ids, run]);

  const handleImport = async (serverId: number) => {
    if (starting !== null) return;
    setStarting(serverId);
    try {
      await startPlayHistoryImport(serverId);
      success('Play history import started.');
      setRun(n => n + 1);
    } catch (err) {
      error(err instanceof Error && err.message ? err.message : 'The import could not be started.');
    } finally {
      setStarting(null);
    }
  };

  const notices = active.flatMap(server => {
    const status = statuses[server.id];
    const notice = status ? playHistoryNotice(status, server.server_nickname, display?.display) : null;
    return notice && status ? [{ server, status, notice }] : [];
  });
  if (!notices.length) return null;
  return (
    <div className="space-y-2">
      {notices.map(({ server, status, notice }) => (
        <Alert key={server.id} variant="info">
          <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
          <AlertTitle>{notice.title}</AlertTitle>
          <AlertDescription>
            <p className="text-sm">{notice.body}</p>
            {status.state !== 'running' && (
              <Button type="button" variant="outline" className="mt-2" disabled={starting !== null} onClick={() => void handleImport(server.id)}>
                {starting === server.id ? <Spinner className="mr-2 size-3" /> : <FontAwesomeIcon icon={faClockRotateLeft} className="mr-2" />}
                Import play history
              </Button>
            )}
          </AlertDescription>
        </Alert>
      ))}
    </div>
  );
};

interface PurgeUsersModalProps {
  onClose: () => void;
  onPurgeComplete?: () => void;
  /** Only this Plex server's users; every Plex server when left out. */
  server?: { id: number; name: string };
}

export const PurgeUsersModal = ({ onClose, onPurgeComplete, server }: PurgeUsersModalProps) => {
  const where = server ? server.name : 'your Plex server';
  const [step, setStep] = useState<'criteria' | 'preview' | 'confirm'>('criteria');
  const [loading, setLoading] = useState(false);
  const [purging, setPurging] = useState(false);
  // What happens to the MUM accounts of people the purge leaves without server accounts.
  const [lastAccountChoice, setLastAccountChoice] = useState<LastServerAccountDecision | null>(null);
  const { current: display } = useAccountDisplay();
  const { success, error } = useAlerts();
  const { servers: plexServers } = useServers({ serviceType: 'plex' });

  // Criteria state
  const [inactiveDays, setInactiveDays] = useState(180);
  const [excludeSharers, setExcludeSharers] = useState(true);
  const [excludeWhitelisted, setExcludeWhitelisted] = useState(true);
  const [ignoreCreationDate, setIgnoreCreationDate] = useState(false);

  // Preview state
  const [eligibleUsers, setEligibleUsers] = useState<PurgeCandidate[]>([]);
  const [selectedUserUuids, setSelectedUserUuids] = useState<Set<string>>(new Set());

  const rule = () => ({
    inactive_days: inactiveDays,
    exclude_sharers: excludeSharers,
    exclude_whitelisted: excludeWhitelisted,
    ignore_creation_date: ignoreCreationDate
  });

  const handlePreview = async () => {
    setLoading(true);
    try {
      const users = await readPurgeCandidates(rule(), server?.id);
      setEligibleUsers(users);

      // Select all users by default
      setSelectedUserUuids(new Set(users.map(u => u.uuid)));

      if (users.length === 0) {
        error('No users match the purge criteria.');
      } else {
        setStep('preview');
      }
    } catch (err) {
      error(`Failed to load eligible users: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      setLoading(false);
    }
  };

  const handleToggleUser = (uuid: string) => {
    setSelectedUserUuids(prev => {
      const newSet = new Set(prev);
      if (newSet.has(uuid)) {
        newSet.delete(uuid);
      } else {
        newSet.add(uuid);
      }
      return newSet;
    });
  };

  const handleToggleAll = () => {
    if (selectedUserUuids.size === eligibleUsers.length) {
      setSelectedUserUuids(new Set());
    } else {
      setSelectedUserUuids(new Set(eligibleUsers.map(u => u.uuid)));
    }
  };

  const handlePurge = async () => {
    if (selectedUserUuids.size === 0) {
      error('Please select at least one user to purge.');
      return;
    }

    setPurging(true);
    try {
      // One prepared removal; Plex confirms each before MUM removes its record.
      const receipt = await purgeUsers(new EditOperationsClient(), Array.from(selectedUserUuids), rule());
      const deleted = receipt.summary.deleted;
      const problems = editOutcomeMessage([receipt]);

      if (problems === null) {
        success(`Successfully purged ${deleted} user${deleted !== 1 ? 's' : ''}.`);
      } else {
        error(`Purged ${deleted} user${deleted !== 1 ? 's' : ''}: ${problems}`);
      }
      // Only after the purge: anyone whose removal failed still has a server
      // account, and the server keeps their MUM account.
      if (lastAccountChoice === 'delete' && losingAccess.length > 0) {
        try {
          const people = await deletePeopleLeftWithoutAccess(new EditOperationsClient(), losingAccess.map(person => person.uuid));
          const removed = people.summary.deleted;
          const kept = editOutcomeMessage([people]);
          if (kept === null) success(`Deleted ${removed} MUM account${removed !== 1 ? 's' : ''}.`);
          else error(`Deleted ${removed} MUM account${removed !== 1 ? 's' : ''}: ${kept}`);
        } catch (err) {
          error(`Couldn't delete their MUM accounts: ${err instanceof Error ? err.message : 'Unknown error'}`);
        }
      }

      onPurgeComplete?.();
      onClose();
    } catch (err) {
      error(`Failed to purge users: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      setPurging(false);
    }
  };

  const serverColor = (id: number) => plexServers.find(server => server.id === id)?.color;
  const selectedUsers = eligibleUsers.filter(user => selectedUserUuids.has(user.uuid));
  const losingAccess = peopleLosingLastServerAccount(
    selectedUsers.map(user => ({ uuid: user.uuid, owner: user.owner_uuid, ownerName: user.owner_name, others: user.owner_other_accounts, othersComplete: user.owner_others_complete })),
    selectedUserUuids, new Set());
  const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

  // One titled section: a heading with its hint over a bordered card.
  const section = (icon: typeof faClock, title: string, hint: string, children: ReactNode) => (
    <section className="space-y-3">
      <div>
        <h4 className="flex items-center gap-2 text-lg font-medium"><FontAwesomeIcon icon={icon} className="text-sm text-primary" />{title}</h4>
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
      <div className="rounded-lg border border-border bg-surface p-4">{children}</div>
    </section>
  );

  const exclusion = (id: string, label: string, hint: string, checked: boolean, set: (value: boolean) => void) => (
    <Label htmlFor={id} className="flex cursor-pointer items-start gap-3 rounded-md p-2 font-normal hover:bg-muted/50">
      <Checkbox id={id} checked={checked} onCheckedChange={value => set(value === true)} className="mt-0.5" />
      <span className="min-w-0"><span className="block text-sm font-medium">{label}</span><span className="block text-xs text-muted-foreground">{hint}</span></span>
    </Label>
  );

  const renderCriteriaStep = (): { body: ReactNode; footer: ReactNode[] } => ({
    body: (
      <div className="space-y-6">
        <Alert variant="warning">
          <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
          <AlertDescription>
            This removes the selected users from {where} and deletes their server accounts and play history from MUM. This action cannot be undone.
          </AlertDescription>
        </Alert>

        <PlexHistoryNotices serverId={server?.id} />

        {section(faClock, 'Inactivity', 'Users who haven’t played anything in this many days.', (
          <div className="space-y-2">
            <Label htmlFor="inactive-days">Inactive for</Label>
            <div className="flex max-w-xs items-center gap-2">
              <Input
                id="inactive-days"
                type="number"
                value={inactiveDays}
                onChange={(e) => setInactiveDays(Math.max(1, parseInt(e.target.value) || 0))}
                min="1"
              />
              <span className="text-sm text-muted-foreground">days</span>
            </div>
          </div>
        ))}

        {section(faFilter, 'Exclusions', 'Users these rules keep are never listed.', (
          <div className="space-y-1">
            {exclusion('exclude-sharers', 'Exclude users who share back', 'People who share their own Plex server with you.', excludeSharers, setExcludeSharers)}
            {exclusion('exclude-whitelisted', 'Exclude whitelisted users', 'Users with purge protection turned on.', excludeWhitelisted, setExcludeWhitelisted)}
            {exclusion('ignore-creation-date', 'Ignore creation date for users who never streamed', 'List never-played users even if they joined recently.', ignoreCreationDate, setIgnoreCreationDate)}
          </div>
        ))}
      </div>
    ),
    footer: [
      <Button key="cancel" onClick={onClose} variant="outline" type="button">
        Cancel
      </Button>,
      <Button key="preview" onClick={handlePreview} disabled={loading} type="button">
        {loading ? <><Spinner className="mr-2 size-3" />Loading...</> : 'Preview Eligible Users'}
      </Button>,
    ],
  });

  const renderPreviewStep = (): { body: ReactNode; footer: ReactNode[] } => ({
    body: (
      <div className="flex h-full min-h-0 flex-col gap-3">
        <p className="text-sm text-muted-foreground">
          Found {plural(eligibleUsers.length, 'user')} matching your criteria. Review and select which users to purge.
        </p>
        <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-surface px-3 py-2">
          <Label htmlFor="select-all" className="flex cursor-pointer items-center gap-3 font-medium">
            <Checkbox
              id="select-all"
              checked={selectedUserUuids.size === eligibleUsers.length && eligibleUsers.length > 0}
              onCheckedChange={handleToggleAll}
            />
            Select all
          </Label>
          <span className="text-sm text-muted-foreground">{selectedUserUuids.size} of {eligibleUsers.length} selected</span>
        </div>

        <div className="min-h-0 flex-1 space-y-2 overflow-y-auto pr-1">
          {eligibleUsers.map((user) => {
            const selected = selectedUserUuids.has(user.uuid);
            return (
              <Label
                key={user.uuid}
                htmlFor={`user-${user.uuid}`}
                className={`flex cursor-pointer flex-wrap items-center gap-3 rounded-lg border p-3 font-normal transition-colors ${selected ? 'border-primary/40 bg-primary/5' : 'border-border bg-surface hover:bg-muted/50'}`}
              >
                <Checkbox id={`user-${user.uuid}`} checked={selected} onCheckedChange={() => handleToggleUser(user.uuid)} />
                <UserAvatar user={{ avatar_url: user.avatar_url, username: user.username, user_type: 'service', service_type: 'plex' }} />
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{user.username || 'Unknown'}</p>
                  {user.email && <p className="truncate text-xs text-muted-foreground">{user.email}</p>}
                </div>
                <div className="flex flex-col items-end gap-1 text-xs text-muted-foreground max-sm:w-full max-sm:items-start max-sm:pl-7">
                  <span style={serverColorStyle('plex', serverColor(user.server_id))}>
                    <ServerBadge color={getServicePalette('plex').avatar} icon={getServiceIcon('plex', 'size-3')} hover={false}>{user.server_name}</ServerBadge>
                  </span>
                  <span className="flex items-center gap-1.5"><FontAwesomeIcon icon={faClock} className="size-3" />{plural(user.days_since_activity, 'day')} inactive · {lastPlayLabel(user, display?.display)}</span>
                </div>
              </Label>
            );
          })}
        </div>
      </div>
    ),
    footer: [
      <Button key="back" onClick={() => setStep('criteria')} variant="outline" type="button">
        Back
      </Button>,
      <Button key="continue" onClick={() => setStep('confirm')} disabled={selectedUserUuids.size === 0} type="button">
        Continue with {plural(selectedUserUuids.size, 'user')}
      </Button>,
    ],
  });

  const shownAvatars = 8;
  const renderConfirmStep = (): { body: ReactNode; footer: ReactNode[] } => ({
    body: (
      <div className="space-y-6">
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
          <AlertTitle>Final confirmation</AlertTitle>
          <AlertDescription>
            You are about to remove {plural(selectedUserUuids.size, 'user')} from {where}. This action cannot be undone.
          </AlertDescription>
        </Alert>

        {section(faUsers, 'Selected users', `These users lose access to ${where}.`, (
          <div className="flex flex-wrap items-center gap-3">
            <div className="flex -space-x-2">
              {selectedUsers.slice(0, shownAvatars).map(user => (
                <span key={user.uuid} title={user.username}>
                  <UserAvatar user={{ avatar_url: user.avatar_url, username: user.username, user_type: 'service', service_type: 'plex' }} className="ring-2 ring-surface" />
                </span>
              ))}
            </div>
            <span className="text-sm text-muted-foreground">
              {selectedUsers.slice(0, 3).map(user => user.username || 'Unknown').join(', ')}
              {selectedUsers.length > 3 ? ` and ${selectedUsers.length - 3} more` : ''}
            </span>
          </div>
        ))}

        <LastServerAccountChoice people={losingAccess} value={lastAccountChoice} onChange={setLastAccountChoice} />

        {section(faFilter, 'Purge criteria', 'Each user is checked against these again just before Plex is asked.', (
          <dl className="grid gap-3 text-sm sm:grid-cols-3">
            <div><dt className="text-xs text-muted-foreground">Inactive for</dt><dd className="font-medium">{plural(inactiveDays, 'day')}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Exclude sharers</dt><dd className="font-medium">{excludeSharers ? 'Yes' : 'No'}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Exclude whitelisted</dt><dd className="font-medium">{excludeWhitelisted ? 'Yes' : 'No'}</dd></div>
          </dl>
        ))}
      </div>
    ),
    footer: [
      <Button key="back" onClick={() => setStep('preview')} variant="outline" type="button">
        Back
      </Button>,
      <Button key="purge" onClick={handlePurge} variant="destructive" disabled={purging || (losingAccess.length > 0 && lastAccountChoice === null)} type="button">
        {purging ? <><Spinner className="mr-2 size-3" />Purging...</> : <><FontAwesomeIcon icon={faTrash} className="mr-2" />Purge {plural(selectedUserUuids.size, 'user')}</>}
      </Button>,
    ],
  });

  const steps = [
    { id: 'criteria', label: 'Criteria' },
    { id: 'preview', label: 'Review' },
    { id: 'confirm', label: 'Confirm' },
  ] as const;
  const stepIndex = steps.findIndex(item => item.id === step);

  const stepTitles = {
    criteria: 'Set Purge Criteria',
    preview: 'Select Users to Purge',
    confirm: 'Confirm Purge'
  };

  const stepDescriptions = {
    criteria: 'Configure the criteria for selecting users to purge based on inactivity and other factors.',
    preview: `Review and select which users you want to remove from ${where}.`,
    confirm: 'Final confirmation before removing the selected users.'
  };

  const { body, footer } =
    step === 'criteria'
      ? renderCriteriaStep()
      : step === 'preview'
      ? renderPreviewStep()
      : renderConfirmStep();

  const handleOpenChange = (open: boolean) => {
    if (!open) {
      onClose();
    }
  };

  return (
    <ResponsiveDialog size="lg"
      open={true}
      onOpenChange={handleOpenChange}
      title={<div className="flex flex-wrap items-center gap-3">
        <div className="flex size-9 items-center justify-center rounded-full bg-destructive/15"><FontAwesomeIcon icon={faUserSlash} className="text-destructive" /></div>
        <span>{stepTitles[step]}</span>
        <ol aria-label="Purge steps" className="flex items-center gap-2 text-xs font-normal sm:mr-8 sm:ml-auto">
          {steps.map((item, index) => (
            <li key={item.id} aria-current={index === stepIndex ? 'step' : undefined}
              className={`flex items-center gap-1.5 ${index === stepIndex ? 'text-foreground' : 'text-muted-foreground'}`}>
              <span className={`flex size-5 items-center justify-center rounded-full text-[11px] ${index < stepIndex ? 'bg-primary/20 text-primary' : index === stepIndex ? 'bg-primary text-primary-foreground' : 'bg-muted'}`}>
                {index < stepIndex ? <FontAwesomeIcon icon={faCheck} className="size-2.5" /> : index + 1}
              </span>
              {item.label}
              {index < steps.length - 1 && <span aria-hidden="true" className="ml-0.5 h-px w-4 bg-border" />}
            </li>
          ))}
        </ol>
      </div>}
      description={stepDescriptions[step]}
      contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
      headerClassName="-mx-6 -mt-6 rounded-t-lg border-b border-border bg-surface-raised px-6 py-3 [&>p]:sr-only"
      footerClassName="-mx-6 -mb-6 rounded-b-lg border-t border-border bg-surface-raised px-6 py-3"
      bodyClassName={step === 'preview' ? 'min-h-0 max-h-none flex-1 overflow-hidden pt-2' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2'}
      footer={footer}
    >
      {body}
    </ResponsiveDialog>
  );
};
