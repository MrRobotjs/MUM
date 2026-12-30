import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faBoxArchive, faClock, faClockRotateLeft, faDownload, faEllipsisVertical, faFolder, faLock, faRotateRight, faShieldHalved, faTrash, faTriangleExclamation, faUpload, type IconDefinition } from '@fortawesome/free-solid-svg-icons';

import { PageHeader } from '../components';
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar';
import { FixedSettingNote } from '../components/settings/FixedSettingNote';
import { Alert, AlertDescription, AlertTitle } from '../components/ui/alert';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../components/ui/card';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '../components/ui/dropdown-menu';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { ResponsiveDialog } from '../components/ui/responsive-dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../components/ui/select';
import { Spinner } from '../components/ui/spinner';
import { Switch } from '../components/ui/switch';
import { narrowPinnedCell, narrowPinnedHead, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../components/ui/table';
import { useAlerts } from '../contexts';
import { useAccountDisplay } from '../hooks/useAccountDisplay';
import { useBackups } from '../hooks/useSettings';
import {
  backupForm, backupPayload, backupProblem, backupProblems, cancelRestore, deleteBackup, downloadBackup, failureTitle, makeBackup, REASONS, restoreBackup, restoreProblem, saveBackups, sendBackupFile,
  type Backup, type BackupForm, type BackupLocation, type BackupRestore, type Backups, type BackupSettings,
} from '../lib/backups';
import { formatBytes } from '../lib/plexResources';
import { cn } from '../lib/utils';

const Section = ({ icon, title, description, children }: { icon: IconDefinition; title: string; description: string; children: ReactNode }) => (
  <Card>
    <CardHeader>
      <div className="flex items-center gap-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
          <FontAwesomeIcon icon={icon} className="size-5 text-primary" />
        </div>
        <div>
          <CardTitle className="mb-1 text-xl font-semibold">{title}</CardTitle>
          <CardDescription>{description}</CardDescription>
        </div>
      </div>
    </CardHeader>
    <CardContent className="space-y-6">{children}</CardContent>
  </Card>
);
const Hint = ({ id, children }: { id?: string; children: ReactNode }) => <p id={id} className="text-xs text-muted-foreground">{children}</p>;
const Warning = ({ children }: { children: ReactNode }) => <p className="text-xs text-amber-600 dark:text-amber-400">{children}</p>;
const Problem = ({ children }: { children: ReactNode }) => <p role="alert" className="text-xs text-destructive">{children}</p>;
const message = (err: unknown) => (err as Error).message;

/** A switch with its name and what it does. */
const Toggle = ({ id, name, checked, onChange, children }: { id: string; name: string; checked: boolean; onChange: (on: boolean) => void; children: ReactNode }) => (
  <div className="flex items-start justify-between gap-4">
    <div className="space-y-1"><Label htmlFor={id}>{name}</Label><Hint id={`${id}-hint`}>{children}</Hint></div>
    <Switch id={id} aria-describedby={`${id}-hint`} checked={checked} onCheckedChange={onChange} />
  </div>
);

/** The restore that is being checked, waits for a restart or didn't work. */
const RestoreMessage = ({ restore, docker, onCancel }: { restore: BackupRestore; docker: boolean; onCancel: () => void }) => {
  const { formatTimestamp } = useAccountDisplay();
  const made = formatTimestamp(restore.made_at);
  const button = (text: string) => <Button type="button" size="sm" variant="outline" className="mt-2 text-foreground" onClick={onCancel}>{text}</Button>;
  if (restore.state === 'checking') {
    return (
      <Alert role="status">
        <Spinner className="size-4" />
        <AlertTitle className="line-clamp-none">Checking the backup from {made}</AlertTitle>
        <AlertDescription><p>Nothing changes until you restart MUM.</p>{button('Cancel the restore')}</AlertDescription>
      </Alert>
    );
  }
  if (restore.state === 'failed') {
    return (
      <Alert variant="warning" role="status">
        <FontAwesomeIcon icon={faTriangleExclamation} />
        <AlertTitle className="line-clamp-none">The backup from {made} can’t be restored</AlertTitle>
        <AlertDescription><p>{restoreProblem(restore.problem)}</p>{button('OK')}</AlertDescription>
      </Alert>
    );
  }
  return (
    <Alert variant="warning" role="status">
      <FontAwesomeIcon icon={faRotateRight} />
      <AlertTitle className="line-clamp-none">Restart MUM to finish restoring</AlertTitle>
      <AlertDescription>
        <p>MUM goes back to the backup from {made} when it starts again. Until then nothing changes.</p>
        <p>{docker ? <>Run <code className="font-mono">docker compose restart</code> in the folder with your compose file.</> : 'Close MUM and open it again.'}</p>
        {button('Cancel the restore')}
      </AlertDescription>
    </Alert>
  );
};

type Chosen = { action: 'download' | 'restore' | 'delete'; backup: Backup } | { action: 'file' };

/** Asks for a password where it is needed, then downloads, restores or deletes a backup. */
const BackupDialog = ({ chosen, onClose, onDone }: { chosen: Chosen; onClose: () => void; onDone: () => Promise<unknown> }) => {
  const { success } = useAlerts();
  const { formatTimestamp } = useAccountDisplay();
  const [password, setPassword] = useState('');
  const [backupPassword, setBackupPassword] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [sent, setSent] = useState<Backup | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const { action } = chosen;
  const backup = chosen.action === 'file' ? sent : chosen.backup;
  const restores = action === 'restore' || action === 'file';
  const waitsForFile = action === 'file' && !sent;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setProblem('');
    try {
      if (waitsForFile) {
        if (file) setSent((await sendBackupFile(file)).data.file);
        return;
      }
      if (!backup) return;
      if (action === 'delete') {
        await deleteBackup(backup.id);
        success('Backup deleted');
      } else if (action === 'download') await downloadBackup(backup.id, password);
      else {
        await restoreBackup(backup.id, password, backupPassword);
        window.scrollTo({ top: 0 });
      }
      await onDone();
      onClose();
    } catch (err) {
      setProblem(message(err));
    } finally {
      setBusy(false);
    }
  };
  const close = () => {
    if (busy) return;
    // A file that isn't restored after all doesn't have to stay on the server.
    if (sent) void deleteBackup(sent.id).catch(() => undefined);
    onClose();
  };

  const words = {
    download: { icon: faDownload, title: 'Download this backup?', button: 'Download' },
    restore: { icon: faClockRotateLeft, title: 'Restore this backup?', button: 'Restore' },
    file: { icon: faClockRotateLeft, title: 'Restore from a file', button: waitsForFile ? 'Continue' : 'Restore' },
    delete: { icon: faTrash, title: 'Delete this backup?', button: 'Delete' },
  }[action];
  const incomplete = waitsForFile ? !file : action !== 'delete' && !password || restores && backup?.protected === true && !backupPassword;
  return (
    <ResponsiveDialog open onOpenChange={(open) => { if (!open) close(); }} icon={words.icon} tone={action === 'delete' ? 'destructive' : undefined} title={words.title}
      description={backup ? `Made: ${formatTimestamp(backup.made_at)}` : 'Such as a backup from another computer'}
      footer={<>
        <Button type="button" variant="outline" disabled={busy} onClick={close}>Cancel</Button>
        <Button type="submit" form="backup-dialog" variant={action === 'delete' ? 'destructive' : 'default'} disabled={busy || incomplete}>{busy ? <Spinner className="size-4" /> : null}{busy && waitsForFile ? 'Sending…' : words.button}</Button>
      </>}>
      <form id="backup-dialog" onSubmit={submit} className="space-y-4 py-4 text-sm">
        {waitsForFile ? (
          <div className="space-y-2">
            <Label htmlFor="backup-file">Backup file</Label>
            <Input id="backup-file" type="file" accept=".mumbackup" disabled={busy} onChange={(e) => { setFile(e.target.files?.[0] ?? null); setProblem(''); }} />
            <Hint>The name ends with .mumbackup.</Hint>
          </div>
        ) : null}
        {action === 'delete' ? <p>The file is removed from the backup folder. This can’t be undone.</p> : null}
        {action === 'download' ? (backup?.protected
          ? <p>Keep it somewhere safe, on another disk or computer. It can only be opened with the backup password it was made with.</p>
          : <p>Keep it somewhere safe. This backup has no password, so anyone who gets the file can read your users’ details and use your servers’ keys.</p>) : null}
        {restores && backup ? <>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Everything in MUM goes back to that moment: people, roles, invites, plans, requests, history and settings.</li>
            <li>Anything that changed in MUM since then is lost.</li>
            <li>Your media servers don’t change. Someone you removed from Plex stays removed.</li>
            <li>Everyone has to sign in again, with the password they had then.</li>
            <li>The address and port MUM uses on this computer stay as they are.</li>
          </ul>
          <p className="text-muted-foreground">MUM backs up how it is now first, so you can go back.</p>
          {backup.protected ? (
            <div className="space-y-2">
              <Label htmlFor="backup-password">Backup password</Label>
              <Input id="backup-password" type="password" autoComplete="off" value={backupPassword} onChange={(e) => setBackupPassword(e.target.value)} />
              <Hint>The one this backup was made with.</Hint>
            </div>
          ) : null}
        </> : null}
        {action !== 'delete' && !waitsForFile ? (
          <div className="space-y-2">
            <Label htmlFor="own-password">Your MUM password</Label>
            <Input id="own-password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
            <Hint>To confirm it’s you.</Hint>
          </div>
        ) : null}
        {problem ? <Problem>{problem}</Problem> : null}
      </form>
    </ResponsiveDialog>
  );
};

const SavedBackups = ({ data, onChoose }: { data: Backups; onChoose: (chosen: Chosen) => void }) => {
  const { formatTimestamp } = useAccountDisplay();
  const owner = data.settings !== null;
  const next = data.next_run_at ? `Next backup: ${formatTimestamp(data.next_run_at)}` : data.settings?.automatic === false ? 'Automatic backups are off' : 'The newest first';
  return (
    <Section icon={faBoxArchive} title="Saved backups" description={next}>
      {data.backups.length === 0 ? <p className="rounded-md border border-dashed p-6 text-center text-sm text-muted-foreground">No backups yet. Choose Back up now to make the first one.</p> : (
        <div className="rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Made</TableHead><TableHead className="max-md:hidden">Why</TableHead><TableHead className="max-md:hidden">MUM version</TableHead><TableHead className="max-md:hidden">Size</TableHead>
                {owner ? <TableHead className={narrowPinnedHead}><span className="sr-only">Actions</span></TableHead> : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.backups.map((backup) => {
                const made = formatTimestamp(backup.made_at);
                return (
                  <TableRow key={backup.id} className="group">
                    <TableCell className="font-medium">
                      <span className="inline-flex items-center gap-2">{made}{backup.protected ? <><FontAwesomeIcon icon={faLock} className="size-3 text-muted-foreground" title="Protected with a password" /><span className="sr-only">Protected with a password</span></> : null}</span>
                      <p className="text-xs font-normal text-muted-foreground md:hidden">{REASONS[backup.reason]}, {formatBytes(backup.size_bytes)}</p>
                    </TableCell>
                    <TableCell className="max-md:hidden">{REASONS[backup.reason]}</TableCell>
                    <TableCell className="text-muted-foreground max-md:hidden">{backup.version || '—'}</TableCell>
                    <TableCell className="text-muted-foreground max-md:hidden">{formatBytes(backup.size_bytes)}{backup.pictures ? ', with pictures' : ''}</TableCell>
                    {owner ? (
                      <TableCell className={cn(narrowPinnedCell, 'text-right')}>
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" aria-label={`Actions for the backup from ${made}`}><FontAwesomeIcon icon={faEllipsisVertical} /></Button></DropdownMenuTrigger>
                          <DropdownMenuContent align="end">
                            <DropdownMenuItem onSelect={() => onChoose({ action: 'download', backup })}><FontAwesomeIcon icon={faDownload} />Download</DropdownMenuItem>
                            <DropdownMenuItem disabled={data.restore !== null && data.restore.state !== 'failed'} onSelect={() => onChoose({ action: 'restore', backup })}><FontAwesomeIcon icon={faClockRotateLeft} />Restore</DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem variant="destructive" onSelect={() => onChoose({ action: 'delete', backup })}><FontAwesomeIcon icon={faTrash} />Delete</DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      </TableCell>
                    ) : null}
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1 basis-72 space-y-1">
          <Hint>MUM checks every backup after making it. It also makes one before an update changes its database, and before each restore.</Hint>
          {owner ? <Hint>Download one now and then and keep it on another computer. Last download: {data.last_downloaded_at ? formatTimestamp(data.last_downloaded_at) : 'never'}.</Hint>
            : <Hint>Only the owner can download, restore or delete backups.</Hint>}
        </div>
        {owner ? <Button variant="outline" disabled={data.restore !== null && data.restore.state !== 'failed'} onClick={() => onChoose({ action: 'file' })}><FontAwesomeIcon icon={faUpload} />Restore from a file</Button> : null}
      </div>
    </Section>
  );
};

const BackupSettingsForm = ({ settings, location, refresh }: { settings: BackupSettings; location: BackupLocation; refresh: () => Promise<unknown> }) => {
  const { success, error: showError } = useAlerts();
  const initial = backupForm(settings, location);
  const [form, setForm] = useState<BackupForm>(initial);
  const [saving, setSaving] = useState(false);
  const [tried, setTried] = useState(false);
  const set = <K extends keyof BackupForm>(field: K, value: BackupForm[K]) => setForm((prev) => ({ ...prev, [field]: value }));
  const dirty = (Object.keys(initial) as (keyof BackupForm)[]).some((field) => form[field] !== initial[field]);
  const problems = backupProblems(form, settings);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setTried(true);
    if (Object.keys(problems).length > 0) return;
    setSaving(true);
    try {
      const { data } = await saveBackups(backupPayload(form, settings, location));
      if (data.settings && data.location) setForm(backupForm(data.settings, data.location));
      setTried(false);
      await refresh();
      success('Settings saved');
    } catch (err) {
      showError(`Couldn’t save the backup settings: ${message(err)}`);
    } finally {
      setSaving(false);
    }
  };

  return (
    <form id="backup-settings-form" onSubmit={handleSubmit} className="space-y-6">
      <Section icon={faClock} title="Automatic backups" description="When MUM makes a backup and how many it keeps">
        <Toggle id="automatic" name="Back up automatically" checked={form.automatic} onChange={(on) => set('automatic', on)}>MUM keeps working while it makes a backup. If one fails, you get a notification.</Toggle>
        {form.automatic ? (
          <div className="grid gap-6 md:grid-cols-3">
            <div className="space-y-2">
              <Label htmlFor="frequency">How often</Label>
              <Select value={form.frequency} onValueChange={(value) => set('frequency', value as BackupForm['frequency'])}>
                <SelectTrigger id="frequency" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent><SelectItem value="day">Every day</SelectItem><SelectItem value="week">Every Monday</SelectItem></SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="time">Time</Label>
              <Input id="time" type="time" value={form.time} aria-invalid={tried && !!problems.time} onChange={(e) => set('time', e.target.value)} />
              {tried && problems.time ? <Problem>{problems.time}</Problem> : <Hint>In the time zone of the computer MUM runs on.</Hint>}
            </div>
            <div className="space-y-2">
              <Label htmlFor="keep">Keep the newest</Label>
              <Select value={form.keep} onValueChange={(value) => set('keep', value)}>
                <SelectTrigger id="keep" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>{['3', '7', '14', '30'].map((count) => <SelectItem key={count} value={count}>{count} backups</SelectItem>)}</SelectContent>
              </Select>
            </div>
          </div>
        ) : null}
        <Hint>Older scheduled backups are deleted after a new one is checked. The last 3 made before an update and before a restore stay, and backups you make by hand stay until you delete them.</Hint>
      </Section>

      <Section icon={faFolder} title="Backup location" description="The folder backups are saved in">
        <div className="space-y-2">
          <Label htmlFor="folder">Backup folder</Label>
          <Input id="folder" value={location.docker ? location.folder : form.folder} readOnly={location.docker} className={location.docker ? 'bg-muted/40 text-muted-foreground' : undefined} spellCheck={false} autoComplete="off" onChange={(e) => set('folder', e.target.value)} />
          {location.docker ? (
            <FixedSettingNote>Managed by Docker, so you change it in your compose file. Under <code className="font-mono text-foreground">volumes</code>, add or change the line <code className="font-mono break-all text-foreground">/mnt/backups:{location.folder}</code>, with your own folder before the colon. Then run <code className="font-mono text-foreground">docker compose up -d</code>. Copy your earlier backups there too if you want to keep them in the list.</FixedSettingNote>
          ) : <Hint>The full path of a folder that exists. Leave it empty for the usual one in MUM’s data folder. Backups you already have stay where they are.</Hint>}
          {location.problem ? <Problem>{backupProblem(location.problem)}</Problem>
            : location.same_disk && (location.docker || form.folder === location.folder) ? <Warning>This is on the same disk as MUM’s data. If that disk breaks, the backups are gone too. {location.docker ? 'Use a folder on another disk' : 'Choose a folder on another disk'}, or download a backup now and then.</Warning> : null}
        </div>
      </Section>

      <Section icon={faShieldHalved} title="Protection and contents" description="A password for backups, and what goes in">
        <div className="space-y-3">
          <Toggle id="protected" name="Protect backups with a password" checked={form.protected} onChange={(on) => setForm((prev) => ({ ...prev, protected: on, password: '', again: '' }))}>A backup holds your users’ details and your servers’ keys. With a password, nobody can read the file without it.</Toggle>
          {form.protected ? (
            <div className="space-y-3 rounded-lg border bg-muted/40 p-4">
              <div className="grid gap-4 md:grid-cols-2">
                <div className="space-y-2">
                  <Label htmlFor="new-backup-password">{settings.protected ? 'New password' : 'Password'}</Label>
                  <Input id="new-backup-password" type="password" autoComplete="new-password" value={form.password} placeholder={settings.protected ? 'Leave empty to keep it' : 'At least 12 characters'} aria-invalid={tried && !!problems.password} onChange={(e) => set('password', e.target.value)} />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="new-backup-password-again">Password again</Label>
                  <Input id="new-backup-password-again" type="password" autoComplete="new-password" value={form.again} aria-invalid={tried && !!problems.password} onChange={(e) => set('again', e.target.value)} />
                </div>
              </div>
              {tried && problems.password ? <Problem>{problems.password}</Problem> : null}
              <Hint>Write it down somewhere outside MUM. Without it the backup can’t be opened, not even by you. Older backups keep the password they were made with.</Hint>
            </div>
          ) : <Warning>Anyone who gets a backup file can read your users’ details and use your servers’ keys.</Warning>}
        </div>
        <Toggle id="pictures" name="Include saved pictures" checked={form.pictures} onChange={(on) => set('pictures', on)}>Posters and avatars. MUM can load them again, so leaving them out keeps backups small.</Toggle>
      </Section>
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => { setForm(initial); setTried(false); }} formId="backup-settings-form" />
    </form>
  );
};

const AdminSettingsBackupsPage = () => {
  const { success, error: showError } = useAlerts();
  const { data, loading, error, refresh } = useBackups();
  const [starting, setStarting] = useState(false);
  const [chosen, setChosen] = useState<Chosen | null>(null);
  const making = starting || data?.making === true;

  // Says how a backup that was being made while the page was open turned out.
  const wasMaking = useRef(false);
  useEffect(() => {
    if (!data) return;
    if (wasMaking.current && !data.making && !data.last_failure) success('Backup made and checked');
    wasMaking.current = data.making;
  }, [data, success]);

  const act = async (action: () => Promise<unknown>, failed: string) => {
    try {
      await action();
      await refresh();
    } catch (err) {
      showError(`${failed}: ${message(err)}`);
    }
  };
  const make = async () => {
    setStarting(true);
    wasMaking.current = true;
    await act(makeBackup, 'Couldn’t start a backup');
    setStarting(false);
  };

  return (
    <div className="space-y-6">
      <PageHeader title="Backups" description="Copies of everything in MUM, in case something goes wrong"
        actions={data ? <Button onClick={() => void make()} disabled={making}>{making ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faBoxArchive} />}{making ? 'Backing up…' : 'Back up now'}</Button> : undefined} />
      {loading && !data ? <div className="flex justify-center py-12"><Spinner className="size-8" /></div> : null}
      {error && !data ? <p role="alert" className="text-sm text-destructive">Couldn’t load the backups: {message(error)}</p> : null}
      {data ? <>
        {data.restore ? <RestoreMessage restore={data.restore} docker={data.location?.docker === true} onCancel={() => void act(cancelRestore, 'Couldn’t cancel the restore')} /> : null}
        {data.last_failure && !making ? <FailureMessage failure={data.last_failure} /> : null}
        <SavedBackups data={data} onChoose={setChosen} />
        {data.settings && data.location ? <BackupSettingsForm settings={data.settings} location={data.location} refresh={refresh} /> : null}
      </> : null}
      {chosen ? <BackupDialog chosen={chosen} onClose={() => setChosen(null)} onDone={refresh} /> : null}
    </div>
  );
};

const FailureMessage = ({ failure }: { failure: NonNullable<Backups['last_failure']> }) => {
  const { formatTimestamp } = useAccountDisplay();
  return (
    <Alert variant="warning" role="status">
      <FontAwesomeIcon icon={faTriangleExclamation} />
      <AlertTitle className="line-clamp-none">{failureTitle(failure.reason)}</AlertTitle>
      <AlertDescription>
        <p>{formatTimestamp(failure.at)}: {backupProblem(failure.problem)}</p>
        <p>{failure.reason === 'before_restore' ? 'MUM couldn’t back up how things are first, so nothing was changed. Fix this, then restore the backup again.' : 'Then choose Back up now to try again.'}</p>
      </AlertDescription>
    </Alert>
  );
};

export default AdminSettingsBackupsPage;
