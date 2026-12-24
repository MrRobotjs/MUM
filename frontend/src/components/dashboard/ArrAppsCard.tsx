import { useEffect, useState, type ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCircleCheck, faCloudArrowDown, faRotate, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons';
import { useAlerts } from '@/contexts';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Progress } from '@/components/ui/progress';
import { useAccountDisplay } from '@/hooks/useAccountDisplay';
import { useArrApps } from '@/hooks/useArrApps';
import { useNow } from '@/hooks/useNow';
import { ARR_APPS, arrAppSlugById } from '@/lib/arrApps';
import { overviewBudget } from '@/lib/arrAppsOverview';
import { fetchArrAppSummaries, fetchIntegrationHealth, resetKeepSearchingTotals, useDashboardData, type ArrAppSummary, type StuckDownloadsSummary } from '@/lib/dashboard';
import { nextRunText } from '@/lib/keepSearching';
import { subscribeToChannel } from '@/lib/realtimeSocket';
import { cn } from '@/lib/utils';
import { arrAppPageLink } from '@/router/appLinks';
import { ArrIcon } from '../arrApps/ArrMark';
import { ConfirmAction, TabHeading } from '../users/AccountSettings';
import './ServerHealth.css';

const HEALTH_LABELS = { unchecked: 'Unknown', online: 'Online', offline: 'Offline', disabled: 'Disabled' } as const;

/**
 * The dashboard's Arr Apps card: one tile per app with Keep searching and
 * Stuck downloads together. The Overview page has the detail.
 */
export const ArrAppsCard = () => {
  const { data, error, mutate } = useDashboardData('dashboard:arr-apps', () => fetchArrAppSummaries(), 30_000);
  const { data: health, mutate: mutateHealth } = useDashboardData('dashboard:integration-health', () => fetchIntegrationHealth(), 30_000);
  const { formatTimestamp } = useAccountDisplay();
  // Only administrators get this summary, so the app list is asked for once it's here.
  const { apps } = useArrApps((data?.length ?? 0) > 0);
  const { success, error: showError } = useAlerts();
  const now = useNow(data?.some(row => [row, row.stuck_downloads].some(run => run.state === 'scheduled' && run.next_run_at)) ?? false);
  const [selected, setSelected] = useState<ArrAppSummary | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => subscribeToChannel('system.keep_searching', event => { if (event.type === 'KeepSearching') void mutate(); }), [mutate]);
  useEffect(() => subscribeToChannel('system.server_health', event => { if (event.type === 'ServerHealth') void mutateHealth(); }), [mutateHealth]);

  const reset = async () => {
    if (!selected || busy) return;
    setBusy(true);
    try {
      await resetKeepSearchingTotals(selected);
      success(`Search totals reset for ${selected.name}.`);
    } catch (err) {
      showError(err instanceof Error ? err.message : 'Could not reset search totals.');
    } finally {
      setSelected(null);
      setBusy(false);
      await mutate();
    }
  };

  if (!data?.length && !error) return null;
  return <Card>
    <CardHeader><TabHeading icon={faCloudArrowDown} title="Arr Apps" description="Keep searching and Stuck downloads for each app." /></CardHeader>
    <CardContent>
      {error ? <p className="text-sm text-destructive">Couldn’t load your Arr apps.</p> : <div className="dashboard-arr-grid">
        {data?.map(row => {
          const status = health?.find(item => item.id === row.app_id)?.status ?? 'unchecked';
          const stuck = row.stuck_downloads;
          const checking = stuck.state !== 'off' && stuck.state !== 'paused';
          const checked = checking && stuck.last_finished_at !== null;
          return <div key={row.app_id} className="dashboard-health-tile flex-col gap-4">
            <div className="flex w-full items-center gap-3">
              <ArrIcon kind={row.kind} />
              <div className="dashboard-health-body">
                <div className="dashboard-health-name">
                  <Link {...arrAppPageLink(arrAppSlugById(apps, row.app_id))} className="truncate font-semibold hover:underline">{row.name}</Link>
                  <span className="dashboard-health-status" data-status={status}>{HEALTH_LABELS[status]}</span>
                </div>
                <span className="text-xs text-muted-foreground">{ARR_APPS[row.kind].name}</span>
              </div>
            </div>
            <dl className="grid w-full grid-cols-3 divide-x text-center">
              {([['Searches', (row.missing_total + row.upgrade_total).toLocaleString(), 'text-primary'],
                ['Stuck', checked ? stuck.stuck.toLocaleString() : '–', !checked ? 'text-muted-foreground' : stuck.stuck ? 'text-status-warning' : ''],
                [stuck.dry_run && checking ? 'Flagged (30d)' : 'Removed (30d)', checked ? (stuck.dry_run ? stuck.would_remove_30d : stuck.removed_30d).toLocaleString() : '–', checked ? '' : 'text-muted-foreground']] as const).map(([label, value, tint]) => (
                <div key={label} className="flex flex-col-reverse gap-1 px-1">
                  <dd className={cn('text-2xl font-semibold tabular-nums', tint)}>{value}</dd>
                  <dt className="text-xs tracking-wide text-muted-foreground uppercase">{label}</dt>
                </div>
              ))}
            </dl>
            <Feature title="Keep searching" state={row.state} idle="Nothing is searched." when={row.state === 'running' ? 'Searching now' : nextRunText(row.next_run_at, now)}>
              <div className="flex justify-between gap-2"><span>Hourly budget</span><span className="font-medium tabular-nums">{overviewBudget(row)}</span></div>
              <Progress value={row.hourly_cap ? Math.min(100, row.hourly_used / row.hourly_cap * 100) : 0} aria-label={`Hourly budget for ${row.name}: ${overviewBudget(row)}`} />
            </Feature>
            <Feature title="Stuck downloads" state={stuck.state} idle="Nothing is checked." when={stuck.state === 'running' ? 'Checking now' : nextRunText(stuck.next_run_at, now, 'check')}>
              <StuckResult stuck={stuck} />
            </Feature>
            <div className="mt-auto flex w-full items-center justify-between gap-2 border-t pt-3">
              <p className="text-xs text-muted-foreground">{row.missing_total.toLocaleString()} missing · {row.upgrade_total.toLocaleString()} {row.upgrade_total === 1 ? 'upgrade' : 'upgrades'}<br />since {formatTimestamp(row.since_at, 'date')}</p>
              <Button type="button" variant="outline" size="sm" disabled={!row.reset_allowed || busy} aria-label={`Reset ${row.name} totals`} title={row.reset_allowed ? 'Reset totals' : 'Wait until the current run finishes'} onClick={() => setSelected(row)}><FontAwesomeIcon icon={faRotate} />Reset</Button>
            </div>
          </div>;
        })}
      </div>}
    </CardContent>
    <ConfirmAction open={selected !== null} onOpenChange={open => { if (!open) setSelected(null); }} title={`Reset ${selected?.name ?? 'app'} totals?`} confirmLabel="Reset totals" busy={busy} onConfirm={() => void reset()}>
      This resets the displayed missing and upgrade search totals. The hourly search limit and run history stay unchanged.
    </ConfirmAction>
  </Card>;
};

/** One feature of an app: when it runs next and its figures, or that it does nothing while off. */
const Feature = ({ title, state, idle, when, children }: { title: string; state: ArrAppSummary['state']; idle: string; when: string; children: ReactNode }) => {
  const resting = state === 'off' || state === 'paused';
  return <section aria-label={title} className="w-full space-y-2 rounded-lg border p-3 text-sm">
    <div className="flex flex-wrap justify-between gap-x-2 text-xs text-muted-foreground">
      <h3 className="tracking-wide whitespace-nowrap uppercase">{title}</h3>
      <span className="whitespace-nowrap tabular-nums">{state === 'off' ? 'Off' : state === 'paused' ? 'Paused' : when}</span>
    </div>
    <div className="flex min-h-9 flex-col justify-center gap-2">
      {resting ? <p className="text-center text-muted-foreground italic">{idle}</p> : children}
    </div>
  </section>;
};

/** What the last check found. */
const StuckResult = ({ stuck }: { stuck: StuckDownloadsSummary }) => {
  const found = [stuck.stuck ? `${stuck.stuck} stuck` : '', stuck.failed_imports ? `${stuck.failed_imports} failed ${stuck.failed_imports === 1 ? 'import' : 'imports'}` : ''].filter(Boolean).join(' · ');
  const checked = stuck.last_finished_at !== null;
  return <div className="flex items-center justify-between gap-2">
    <p className={cn('flex items-center gap-2', !checked ? 'text-muted-foreground' : found && 'text-status-warning')}>
      {checked && <FontAwesomeIcon icon={found ? faTriangleExclamation : faCircleCheck} className={cn(!found && 'text-status-success')} />}
      {!checked ? 'Not checked yet' : found || 'Nothing stuck'}
    </p>
    {stuck.dry_run && <Badge variant="outline" className="font-normal text-muted-foreground">Dry run</Badge>}
  </div>;
};
