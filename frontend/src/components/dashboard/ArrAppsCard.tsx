import { useEffect, useState, type ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { faCircleCheck, faCloudArrowDown, faHourglassHalf, faMagnifyingGlass, faRotate, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons';
import { useAlerts } from '@/contexts';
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
      {error ? <p className="text-sm text-destructive">Couldn’t load your Arr apps.</p> : <div className="dashboard-health-grid">
        {data?.map(row => {
          const status = health?.find(item => item.id === row.app_id)?.status ?? 'unchecked';
          const stuck = row.stuck_downloads;
          return <div key={row.app_id} className="dashboard-health-tile flex-col">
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
            <Feature icon={faMagnifyingGlass} title="Keep searching" state={row.state} when={row.state === 'running' ? 'Searching now' : nextRunText(row.next_run_at, now)}>
              <div className="flex justify-between gap-2"><span className="text-muted-foreground">Searches this hour</span><span className="font-medium tabular-nums">{overviewBudget(row).replace(' this hour, no cap', '')}</span></div>
              <Progress value={row.hourly_cap ? Math.min(100, row.hourly_used / row.hourly_cap * 100) : 0} aria-label={`Searches this hour for ${row.name}`} />
              <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                <span>{row.missing_total.toLocaleString()} missing · {row.upgrade_total.toLocaleString()} upgrade searches<br />since {formatTimestamp(row.since_at, 'date')}</span>
                <Button type="button" variant="ghost" size="icon" className="size-7 shrink-0" disabled={!row.reset_allowed || busy} aria-label={`Reset ${row.name} totals`} title={row.reset_allowed ? 'Reset totals' : 'Wait until the current run finishes'} onClick={() => setSelected(row)}><FontAwesomeIcon icon={faRotate} className="size-3" /></Button>
              </div>
            </Feature>
            <Feature icon={faHourglassHalf} title="Stuck downloads" state={stuck.state} when={stuck.state === 'running' ? 'Checking now' : nextRunText(stuck.next_run_at, now, 'check')}>
              <StuckSummary stuck={stuck} />
            </Feature>
          </div>;
        })}
      </div>}
    </CardContent>
    <ConfirmAction open={selected !== null} onOpenChange={open => { if (!open) setSelected(null); }} title={`Reset ${selected?.name ?? 'app'} totals?`} confirmLabel="Reset totals" busy={busy} onConfirm={() => void reset()}>
      This resets the displayed missing and upgrade search totals. The hourly search limit and run history stay unchanged.
    </ConfirmAction>
  </Card>;
};

/** One feature of an app: its name with when it runs next, then its figures. */
const Feature = ({ icon, title, state, when, children }: { icon: IconDefinition; title: string; state: ArrAppSummary['state']; when: string; children: ReactNode }) => (
  <section aria-label={title} className="w-full space-y-2 border-t pt-3 text-sm">
    <div className="flex items-center justify-between gap-2">
      <h3 className="flex items-center gap-2 font-medium"><FontAwesomeIcon icon={icon} className="text-xs text-muted-foreground" />{title}</h3>
      <span className="text-xs text-muted-foreground tabular-nums">{state === 'off' ? 'Off' : state === 'paused' ? 'Paused' : when}</span>
    </div>
    {children}
  </section>
);

/** What was wrong at the last check, and what was removed lately. */
const StuckSummary = ({ stuck }: { stuck: StuckDownloadsSummary }) => {
  const found = [stuck.stuck ? `${stuck.stuck} stuck` : '', stuck.failed_imports ? `${stuck.failed_imports} failed ${stuck.failed_imports === 1 ? 'import' : 'imports'}` : ''].filter(Boolean).join(' · ');
  const checked = stuck.last_finished_at !== null;
  const off = stuck.state === 'off';
  return <>
    <p className={found && !off ? 'text-status-warning' : 'text-muted-foreground'}>
      {checked && !off && <FontAwesomeIcon icon={found ? faTriangleExclamation : faCircleCheck} className={cn('mr-1.5', !found && 'text-status-success')} />}
      {!checked ? 'Not checked yet' : found || 'Nothing stuck'}
    </p>
    <p className="text-xs text-muted-foreground">{off ? checked ? 'At the last check, before it was turned off' : 'Turn it on in the app’s settings' : stuck.dry_run ? `Dry run: ${stuck.would_remove_30d} flagged in 30 days` : `${stuck.removed_30d} removed in 30 days`}</p>
  </>;
};
