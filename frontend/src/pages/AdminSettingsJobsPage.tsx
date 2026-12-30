import { useEffect, useState } from 'react';
import useSWR from 'swr';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faClock, faPen, faPlay, faCircleInfo } from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { BackupJobRow } from '../components/settings/BackupJobRow';
import { NextRunCells, TaskState } from '../components/settings/NextRunCells';
import { RefreshRunLog } from '../components/settings/RefreshRunLog';
import { ServerChip } from '../components/settings/ServerChip';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../components/ui/card';
import { Checkbox } from '../components/ui/checkbox';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { Spinner } from '@/components/ui/spinner';
import { narrowPinnedCell, narrowPinnedHead, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useAlerts } from '../contexts';
import { useAuth } from '../contexts/AuthContext';
import { useAccountDisplay } from '../hooks/useAccountDisplay';
import { isTaskRunning, useScheduledTasks, type ScheduledTask } from '../hooks/useScheduledTasks';
import { scheduledTaskState } from '../lib/providerSocketDetails';
import { formatTaskInterval } from '../lib/scheduledTaskDisplay';
import { cn } from '../lib/utils';
import { startLibrariesRefresh } from '../lib/serverLibraries';
import { fetchRefreshSettings, jobSettings, saveRefreshSettings, validIntervalHours, withJobSettings, type JobSettings, type RefreshSettings } from '../lib/serverRefreshSettings';
import { syncServerUsers, userSyncChanges } from '../lib/userSync';
import { autoLanguageJobState, fetchAutoLanguagesList, runAutoLanguagesNow, type AutoLanguages } from '../lib/autoLanguages';
import { AutoLanguagesDialog } from '../components/mediaServices/AutoLanguagesDialog';

const noTasks: ScheduledTask[] = [];
const OUTCOMES: Record<ScheduledTask['last_code'], string> = { NEVER_RUN: 'Never run', SUCCEEDED: 'Succeeded', WARNINGS: 'Succeeded with warnings', FAILED: 'Failed', CANCELLED: 'Cancelled', INTERRUPTED: 'Interrupted' };

const AUTO_LANGUAGE_STATES = { off: 'Off', running: 'Running', recovering: 'Recovering', scheduled: 'Scheduled', paused: 'Paused' } as const;

/**
 * Jobs: each server's users and libraries refreshes, with their schedule, and
 * each Plex server's Auto Languages check, and MUM's own backup. Edit sets how one runs; Run now starts it.
 */
export const AdminSettingsJobsPage = () => {
  const { success, error: showError } = useAlerts();
  const { current: displaySettings, formatTimestamp } = useAccountDisplay();
  const { user, hasPermission } = useAuth();
  const canEditServers = hasPermission('edit_media_servers');
  const canSchedule = canEditServers || hasPermission('system_settings');
  const canSyncLibraries = hasPermission('sync_libraries');
  const canSetLanguages = hasPermission('auto_languages');
  const canBackUp = hasPermission('make_backups');
  const shown = [canSchedule && "each server's users and libraries", canSetLanguages && "each Plex server's Auto Languages check", canBackUp && "MUM's own backup"].filter(part => part !== false);
  const actor = user?.uuid;
  const refreshes = useScheduledTasks();
  // The refreshes belong to Edit Media Servers and System Settings, the Auto Languages checks to Auto Languages.
  const { tasks, loading, error, runtimeAvailable, checkpointError, refresh } = canSchedule ? refreshes
    : { ...refreshes, tasks: noTasks, loading: false, error: undefined, runtimeAvailable: true, checkpointError: false };
  const [detailsId, setDetailsId] = useState<string | null>(null);
  const [editing, setEditing] = useState<{ task: ScheduledTask; settings: RefreshSettings; draft: JobSettings } | null>(null);
  const [saving, setSaving] = useState(false);
  const [starting, setStarting] = useState<string | null>(null);
  const details = tasks.find(task => task.id === detailsId) ?? null;
  const languages = useSWR(actor && canSetLanguages ? ['/api/settings/auto-languages', actor] : null, () => fetchAutoLanguagesList(), { refreshInterval: 60000 });
  const [languagesOf, setLanguagesOf] = useState<AutoLanguages | null>(null);
  // Job changes announced for the refresh jobs also cover the Auto Languages checks.
  useEffect(() => { void languages.mutate().catch(() => undefined); }, [tasks]);
  const runLanguages = async (job: AutoLanguages) => {
    if (starting) return;
    setStarting(`auto-languages-${job.server_id}`);
    try {
      await runAutoLanguagesNow(job.server_id);
      success(`Auto Languages check started for ${job.server_name}.`);
      await languages.mutate().catch(() => undefined);
    } catch (err) {
      showError(err instanceof Error ? err.message : 'The job could not be started.');
    } finally {
      setStarting(null);
    }
  };

  useEffect(() => { setDetailsId(null); setEditing(null); }, [actor]);
  // The Activity menu links here with ?task=…: open that job once it loads.
  const { task: linkedTask } = useSearch({ from: '/admin/settings/jobs' });
  const navigate = useNavigate();
  useEffect(() => {
    if (!linkedTask || loading) return;
    if (tasks.some(task => task.id === linkedTask)) setDetailsId(linkedTask);
    void navigate({ to: '/admin/settings/jobs', search: {}, replace: true });
  }, [linkedTask, loading]);

  const edit = async (task: ScheduledTask) => {
    try {
      const settings = await fetchRefreshSettings(task.server_id);
      setEditing({ task, settings, draft: jobSettings(settings, task.scope) });
    } catch {
      showError('The job settings could not be loaded.');
    }
  };
  const save = async () => {
    if (!editing || saving || !validIntervalHours(editing.draft.interval_hours)) return;
    setSaving(true);
    try {
      await saveRefreshSettings(editing.task.server_id, withJobSettings(editing.settings, editing.task.scope, editing.draft));
      setEditing(null);
      success('Job saved.');
      await refresh().catch(() => undefined);
    } catch {
      showError('Could not confirm the save. Refresh the page and check the job before trying again.');
    } finally {
      setSaving(false);
    }
  };
  // Run now runs the job as it is set: libraries include episodes and tracks when the job does.
  const run = async (task: ScheduledTask) => {
    if (starting) return;
    setStarting(task.id);
    try {
      if (task.scope === 'users') {
        success(`Refreshed ${task.server_name} users: ${userSyncChanges(await syncServerUsers(task.server_id))}`);
      } else {
        const settings = await fetchRefreshSettings(task.server_id);
        await startLibrariesRefresh(task.server_id, settings.include_episodes_and_tracks);
        success('Library sync started. Its progress shows in the Activity menu.');
      }
      await refresh().catch(() => undefined);
    } catch (err) {
      showError(err instanceof Error ? err.message : 'The job could not be started.');
    } finally {
      setStarting(null);
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader title="Jobs" description={`What MUM does on its own: ${shown.length > 1 ? `${shown.slice(0, -1).join(', ')}, and ` : ''}${shown[shown.length - 1]}. Edit how a job runs${canEditServers || canSyncLibraries || canSetLanguages || canBackUp ? ', or run it now' : ''}.`} />
      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faClock} className="size-5 text-primary" />
            </div>
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">Jobs</CardTitle>
              <CardDescription>{checkpointError ? 'A scheduler checkpoint failed. Refresh and check the jobs.' : runtimeAvailable || loading ? 'Jobs run on their own while MUM is running.' : 'Scheduler is stopped; saved settings apply when it starts.'}</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {error && <div className="mb-4 text-sm text-muted-foreground">Jobs are unavailable. <Button variant="outline" onClick={() => void refresh().catch(() => {})}>Refresh jobs</Button></div>}
          {loading && <div className="mb-4 flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4 text-muted-foreground" />Loading jobs...</div>}
          <div className="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Job</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Interval</TableHead>
                  <TableHead>Next Run In</TableHead>
                  <TableHead className="max-md:hidden">Next Run Time</TableHead>
                  <TableHead className={narrowPinnedHead}><span className="sr-only">Actions</span></TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {!loading && !error && tasks.length === 0 && (languages.data ?? []).length === 0 && !canBackUp && <TableRow><TableCell colSpan={6} className="text-muted-foreground">No jobs yet.{canEditServers && ' Add a media server to refresh its users and libraries.'}</TableCell></TableRow>}
                {canBackUp && <BackupJobRow />}
                {tasks.map(task => {
                  const running = isTaskRunning(task);
                  const busy = running || starting === task.id;
                  return (
                    <TableRow key={task.id} className="group cursor-pointer transition-colors hover:bg-muted/50" onClick={() => setDetailsId(task.id)}>
                      <TableCell className="min-w-36 font-medium whitespace-normal md:whitespace-nowrap"><div className="flex flex-wrap items-center gap-2"><span>{task.name}</span><ServerChip server={task} /></div></TableCell>
                      <TableCell>{running ? <span className="inline-flex items-center gap-1 text-xs text-emerald-600"><Spinner className="size-3" />{task.state === 'running' ? 'Running' : 'Recovering'}</span> : <TaskState state={scheduledTaskState(task.state)} />}</TableCell>
                      <TableCell>{formatTaskInterval(task.interval_seconds)}</TableCell>
                      {/* Server refreshes run one at a time, so a due job can wait for another server's refresh to finish. */}
                      <NextRunCells value={task.next_run_time} display={displaySettings?.display} empty="Not scheduled" dueLabel="Waiting to start"
                        status={task.state === 'running' ? 'Running now' : task.state === 'recovering' ? 'Finishing an earlier run' : undefined} />
                      <TableCell className={cn(narrowPinnedCell, 'text-right')}>
                        <div className="flex justify-end gap-1" onClick={event => event.stopPropagation()}>
                          <Button type="button" variant="ghost" size="icon" aria-label={`Edit ${task.name.toLowerCase()} for ${task.server_name}`} title="Edit" onClick={() => void edit(task)}>
                            <FontAwesomeIcon icon={faPen} />
                          </Button>
                          {(task.scope === 'users' ? canEditServers : canSyncLibraries) && <Button type="button" variant="ghost" size="icon" aria-label={`Run ${task.name.toLowerCase()} for ${task.server_name} now`} title={running ? 'Running' : 'Run now'} disabled={busy || starting !== null} onClick={() => void run(task)}>
                            {busy ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPlay} />}
                          </Button>}
                        </div>
                      </TableCell>
                    </TableRow>
                  );
                })}
                {(languages.data ?? []).map(job => {
                  const state = autoLanguageJobState(job);
                  const running = state === 'running' || state === 'recovering';
                  const id = `auto-languages-${job.server_id}`;
                  const chip = { provider: 'plex', server_id: job.server_id, server_name: job.server_name };
                  return (
                    <TableRow key={id} className="group cursor-pointer transition-colors hover:bg-muted/50" onClick={() => setLanguagesOf(job)}>
                      <TableCell className="min-w-36 font-medium whitespace-normal md:whitespace-nowrap"><div className="flex flex-wrap items-center gap-2"><span>Auto Languages check</span><ServerChip server={chip} /></div></TableCell>
                      <TableCell>{running ? <span className="inline-flex items-center gap-1 text-xs text-emerald-600"><Spinner className="size-3" />{AUTO_LANGUAGE_STATES[state]}</span> : <TaskState state={scheduledTaskState(state === 'off' ? 'disabled' : state)} label={AUTO_LANGUAGE_STATES[state]} />}</TableCell>
                      <TableCell>{job.nightly ? `Daily at ${job.nightly_time}` : 'Run now only'}</TableCell>
                      <NextRunCells value={job.enabled ? job.next_run_at : null} display={displaySettings?.display} empty="Not scheduled" dueLabel="Waiting to start"
                        status={state === 'running' ? 'Running now' : state === 'recovering' ? 'Finishing an earlier run' : undefined} />
                      <TableCell className={cn(narrowPinnedCell, 'text-right')}>
                        <div className="flex justify-end gap-1" onClick={event => event.stopPropagation()}>
                          <Button type="button" variant="ghost" size="icon" aria-label={`Edit Auto Languages for ${job.server_name}`} title="Edit" onClick={() => setLanguagesOf(job)}>
                            <FontAwesomeIcon icon={faPen} />
                          </Button>
                          <Button type="button" variant="ghost" size="icon" aria-label={`Run the Auto Languages check for ${job.server_name} now`} title={!job.enabled ? 'Turn Auto Languages on to run it' : running ? 'Running' : 'Run now'}
                            disabled={!job.enabled || running || starting !== null} onClick={() => void runLanguages(job)}>
                            {running || starting === id ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPlay} />}
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>

      {languagesOf ? (
        <AutoLanguagesDialog server={{ id: languagesOf.server_id, server_nickname: languagesOf.server_name }} open
          onOpenChange={open => { if (!open) setLanguagesOf(null); }} onSaved={() => void languages.mutate().catch(() => undefined)} />
      ) : null}

      <ResponsiveDialog icon={faClock} open={editing !== null} onOpenChange={open => { if (!open && !saving) setEditing(null); }}
        title={editing ? `Edit ${editing.task.name.toLowerCase()}` : 'Edit job'} description={editing?.task.server_name}
        footer={<><Button variant="outline" disabled={saving} onClick={() => setEditing(null)}>Cancel</Button><Button disabled={saving || !editing || !validIntervalHours(editing.draft.interval_hours)} onClick={() => void save()}>{saving ? 'Saving...' : 'Save'}</Button></>}>
        {editing && (
          <div className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="job-interval">Run every (hours)</Label>
              <Input id="job-interval" type="number" min={1} max={8760} value={editing.draft.interval_hours} disabled={saving}
                onChange={event => setEditing({ ...editing, draft: { ...editing.draft, interval_hours: Number(event.target.value) } })} />
            </div>
            <div className="flex items-center gap-2">
              <Checkbox id="job-on-startup" checked={editing.draft.on_startup} disabled={saving} onCheckedChange={value => setEditing({ ...editing, draft: { ...editing.draft, on_startup: value === true } })} />
              <Label htmlFor="job-on-startup">Run when MUM starts</Label>
            </div>
            {editing.task.scope === 'libraries' && (
              <div className="space-y-1">
                <div className="flex items-center gap-2">
                  <Checkbox id="job-children" checked={editing.draft.include_episodes_and_tracks} disabled={saving} onCheckedChange={value => setEditing({ ...editing, draft: { ...editing.draft, include_episodes_and_tracks: value === true } })} />
                  <Label htmlFor="job-children">Include TV episodes and music tracks</Label>
                </div>
                <p className="text-sm text-muted-foreground">Applies to supported TV and music libraries. It makes each run take much longer.</p>
              </div>
            )}
          </div>
        )}
      </ResponsiveDialog>

      <ResponsiveDialog icon={faCircleInfo} size="md" open={details !== null} onOpenChange={open => { if (!open) setDetailsId(null); }}
        title={details ? details.name : 'Job details'} description={details?.server_name}
        footer={<Button variant="outline" onClick={() => setDetailsId(null)}>Close</Button>}>
        {details && (
          <div className="space-y-6">
            <div className="rounded-lg border bg-muted/30 p-4">
              <p className="text-sm leading-relaxed">{details.scope === 'users' ? "Reads this server's user accounts and updates MUM's list." : "Reads this server's libraries and their items, and updates MUM's list."}</p>
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              {[
                ['State', <TaskState key="state" state={scheduledTaskState(details.state)} />],
                ['Last outcome', OUTCOMES[details.last_code] ?? 'Unknown'],
                ['Interval', formatTaskInterval(details.interval_seconds)],
                ['Next run', details.next_run_time ? formatTimestamp(details.next_run_time) : 'Not scheduled'],
                ['Last started', details.started_at ? formatTimestamp(details.started_at) : 'Never'],
                ['Last finished', details.finished_at ? formatTimestamp(details.finished_at) : 'Never'],
                ['Attempts', String(details.attempts)],
              ].map(([label, value]) => (
                <div key={String(label)} className="space-y-1 rounded-lg border bg-surface p-3">
                  <div className="text-xs font-medium text-muted-foreground">{label}</div>
                  <div className="text-sm break-all">{value}</div>
                </div>
              ))}
            </div>
            <RefreshRunLog server={details.server_id} scope={details.scope} runningSince={details.state === 'running' ? details.started_at : null} progress={details.progress} />
          </div>
        )}
      </ResponsiveDialog>
    </div>
  );
};

export default AdminSettingsJobsPage;
