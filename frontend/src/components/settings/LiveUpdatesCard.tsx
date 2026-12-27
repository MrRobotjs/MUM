import { useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCheck, faPlug, faXmark } from '@fortawesome/free-solid-svg-icons';
import { Button } from '../ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../ui/card';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Spinner } from '../ui/spinner';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../ui/table';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { useActivityMonitoring } from '../../hooks/useActivityMonitoring';
import type { MonitorTask } from '../../lib/activityMonitoring';
import { lastUpdate, liveConnection, liveConnectionProblem, providerSocketSubscriptions } from '../../lib/providerSocketDetails';
import { ServerChip } from './ServerChip';

const TONES = { good: 'text-emerald-600', waiting: 'text-amber-600 dark:text-amber-400', bad: 'text-red-600', off: 'text-muted-foreground' };

function ConnectionState({ task }: { task: MonitorTask }) {
  const { label, tone } = liveConnection(task);
  return (
    <span className={`inline-flex items-center gap-1 text-xs ${TONES[tone]}`}>
      {tone === 'waiting' ? <Spinner className="size-3" /> : tone === 'off' ? null : <FontAwesomeIcon icon={tone === 'good' ? faCheck : faXmark} aria-hidden="true" />}
      {label}
    </span>
  );
}

/** Live updates: whether each server is telling MUM about playback as it happens. */
export function LiveUpdatesCard() {
  const { actor, snapshot, loading, error, refresh } = useActivityMonitoring();
  const { formatTimestamp } = useAccountDisplay();
  const updated = (task: MonitorTask) => { const last = lastUpdate(task); return 'at' in last ? formatTimestamp(last.at) : last.note; };
  const [detailsId, setDetailsId] = useState<string | null>(null);
  // Only administrators may read this.
  if (!actor) return null;
  const servers = (snapshot?.tasks ?? []).slice().sort((a, b) => a.provider.localeCompare(b.provider) || a.server_name.localeCompare(b.server_name));
  const details = servers.find(task => task.server_id === detailsId);
  const problem = details && liveConnection(details).tone !== 'good' ? liveConnectionProblem(details.socket_error) : null;
  const subscription = details && providerSocketSubscriptions(details);
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faPlug} className="size-5 text-primary" />
          </div>
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Live updates</CardTitle>
            <CardDescription>Whether each server tells MUM about playback as it happens. After a drop, MUM reconnects on its own.</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent>
        {error ? (
          <div className="text-sm text-muted-foreground">Live updates are unavailable. <Button variant="outline" onClick={() => void refresh().catch(() => {})}>Refresh live updates</Button></div>
        ) : loading ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4 text-muted-foreground" />Loading live updates...</div>
        ) : servers.length === 0 ? (
          <p className="text-sm text-muted-foreground">Plex, Jellyfin, Emby and Tofa servers show here once you add one.</p>
        ) : (
          <div className="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Server</TableHead>
                  <TableHead>Connection</TableHead>
                  <TableHead>Last update</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {servers.map(task => (
                  <TableRow key={task.server_id} className="cursor-pointer hover:bg-muted/50" onClick={() => setDetailsId(task.server_id)}>
                    <TableCell className="whitespace-normal">
                      <button type="button" className="rounded-full focus-visible:ring-2 ring-sidebar-ring" aria-label={`Connection details for ${task.server_name}`} onClick={event => { event.stopPropagation(); setDetailsId(task.server_id); }}><ServerChip server={task} /></button>
                    </TableCell>
                    <TableCell><ConnectionState task={task} /></TableCell>
                    <TableCell className="text-sm whitespace-normal">{updated(task)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>

      <ResponsiveDialog icon={faPlug} open={detailsId !== null} onOpenChange={open => { if (!open) setDetailsId(null); }} title="Connection details" description={details?.server_name}
        footer={<Button variant="outline" onClick={() => setDetailsId(null)}>Close</Button>}>
        {details && subscription ? (
          <div className="space-y-4">
            <div className="space-y-2 rounded-lg border bg-muted/30 p-4">
              <div className="flex flex-wrap items-center gap-2"><ServerChip server={details} /><ConnectionState task={details} /></div>
              {problem && <p className="text-sm text-muted-foreground">{problem}</p>}
            </div>
            <div className="space-y-3 rounded-lg border bg-muted/30 p-4">
              <h3 className="text-sm font-semibold">What the server sends</h3>
              <p className="text-sm">{subscription.subscription}</p>
              <p className="text-xs text-muted-foreground">MUM accepts these notification types; this is not a list of messages currently being received.</p>
              <div className="flex flex-wrap gap-2">{subscription.events.map(event => <span key={event} className="inline-flex items-center rounded-full bg-primary/10 px-3 py-1 text-xs text-primary">{event}</span>)}</div>
            </div>
          </div>
        ) : <p className="text-sm text-muted-foreground">This server's connection can't be read right now.</p>}
      </ResponsiveDialog>
    </Card>
  );
}
