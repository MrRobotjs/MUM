import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faBoxArchive, faPen, faPlay } from '@fortawesome/free-solid-svg-icons';

import { useAlerts } from '../../contexts';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { useBackups } from '../../hooks/useSettings';
import { backupJob, backupProblem, makeBackup } from '../../lib/backups';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Spinner } from '../ui/spinner';
import { narrowPinnedCell, TableCell, TableRow } from '../ui/table';
import { NextRunCells, TaskState } from './NextRunCells';

const BACKUPS_PAGE = '/admin/settings/backups';

/** MUM's own backup, among the jobs. How it runs is set on the Backups page. */
export const BackupJobRow = () => {
  const { success, error: showError } = useAlerts();
  const { current, formatTimestamp } = useAccountDisplay();
  const { data, refresh } = useBackups();
  const [starting, setStarting] = useState(false);
  const [open, setOpen] = useState(false);
  if (!data) return null;
  const job = backupJob(data);
  const running = data.making || starting;
  const state = running
    ? <span className="inline-flex items-center gap-1 text-xs text-emerald-600"><Spinner className="size-3" />Running</span>
    : <TaskState state={data.next_run_at ? 'active' : 'inactive'} label={data.next_run_at ? 'Scheduled' : 'Off'} />;
  const run = async () => {
    setStarting(true);
    try {
      await makeBackup();
      success('Backup started.');
      await refresh();
    } catch (err) {
      showError(err instanceof Error ? err.message : 'The backup could not be started.');
    } finally {
      setStarting(false);
    }
  };
  return (
    <>
      <TableRow className="group cursor-pointer transition-colors hover:bg-muted/50" onClick={() => setOpen(true)}>
        <TableCell className="min-w-36 font-medium whitespace-normal md:whitespace-nowrap">Back up MUM</TableCell>
        <TableCell>{state}</TableCell>
        <TableCell>{job.schedule}</TableCell>
        <NextRunCells value={data.next_run_at} display={current?.display} empty="Not scheduled" dueLabel="Waiting to start" status={running ? 'Running now' : undefined} />
        <TableCell className={cn(narrowPinnedCell, 'text-right')}>
          <div className="flex justify-end gap-1" onClick={(event) => event.stopPropagation()}>
            {data.settings ? <Button variant="ghost" size="icon" asChild><Link to={BACKUPS_PAGE} aria-label="Edit how MUM is backed up" title="Edit"><FontAwesomeIcon icon={faPen} /></Link></Button> : null}
            <Button type="button" variant="ghost" size="icon" aria-label="Back up MUM now" title={running ? 'Running' : 'Run now'} disabled={running} onClick={() => void run()}>
              {running ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPlay} />}
            </Button>
          </div>
        </TableCell>
      </TableRow>
      <ResponsiveDialog icon={faBoxArchive} size="md" open={open} onOpenChange={setOpen} title="Back up MUM" description="A copy of everything in MUM"
        footer={<><Button variant="outline" onClick={() => setOpen(false)}>Close</Button><Button asChild><Link to={BACKUPS_PAGE}>Open Backups</Link></Button></>}>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {[
            ['State', state],
            ['Last outcome', job.outcome],
            ['Interval', job.schedule],
            ['Next run', data.next_run_at ? formatTimestamp(data.next_run_at) : 'Not scheduled'],
            ['Last run', job.lastRun ? formatTimestamp(job.lastRun) : 'Never'],
          ].map(([label, value]) => (
            <div key={String(label)} className="space-y-1 rounded-lg border bg-surface p-3">
              <div className="text-xs font-medium text-muted-foreground">{label}</div>
              <div className="text-sm">{value}</div>
            </div>
          ))}
        </div>
        {data.last_failure ? <p className="mt-4 text-sm text-destructive">{backupProblem(data.last_failure.problem)}</p> : null}
      </ResponsiveDialog>
    </>
  );
};
