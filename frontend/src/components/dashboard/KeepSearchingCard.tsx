import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faMagnifyingGlass, faRotate } from '@fortawesome/free-solid-svg-icons';
import { useAlerts } from '@/contexts';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { useAccountDisplay } from '@/hooks/useAccountDisplay';
import { arrAppPageLink } from '@/router/appLinks';
import { useArrApps } from '@/hooks/useArrApps';
import { arrAppSlugById } from '@/lib/arrApps';
import { fetchIntegrationHealth, fetchKeepSearchingDashboard, resetKeepSearchingTotals, useDashboardData, type KeepSearchingDashboardRow } from '@/lib/dashboard';
import { subscribeToChannel } from '@/lib/realtimeSocket';
import { ArrIcon } from '../arrApps/ArrMark';
import { ConfirmAction, TabHeading } from '../users/AccountSettings';
import './ServerHealth.css';

export function keepSearchingCountdown(next: string, now: number): string {
  const seconds = Math.max(0, Math.ceil((Date.parse(next) - now) / 1000));
  if (!seconds) return 'Due now';
  const hours = Math.floor(seconds / 3600), minutes = Math.floor(seconds % 3600 / 60), remainder = seconds % 60;
  return hours > 0 ? `${hours}h ${minutes}m ${remainder}s` : minutes > 0 ? `${minutes}m ${remainder}s` : `${remainder}s`;
}

export const KeepSearchingCard = () => {
  const { data, error, mutate } = useDashboardData('dashboard:keep-searching', () => fetchKeepSearchingDashboard(), 30_000);
  const { data: health, mutate: mutateHealth } = useDashboardData('dashboard:integration-health', () => fetchIntegrationHealth(), 30_000);
  const { formatTimestamp } = useAccountDisplay();
  // Only administrators get this summary, so the app list is asked for once it's here.
  const { apps } = useArrApps((data?.length ?? 0) > 0);
  const { success, error: showError } = useAlerts();
  const [now, setNow] = useState(Date.now);
  const [selected, setSelected] = useState<KeepSearchingDashboardRow | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => subscribeToChannel('system.keep_searching', event => { if (event.type === 'KeepSearching') void mutate(); }), [mutate]);
  useEffect(() => subscribeToChannel('system.server_health', event => { if (event.type === 'ServerHealth') void mutateHealth(); }), [mutateHealth]);
  useEffect(() => {
    if (!data?.some(row => row.state === 'scheduled' && row.next_run_at)) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [data]);

  const reset = async () => {
    if (!selected || busy) return;
    setBusy(true);
    try {
      await resetKeepSearchingTotals(selected);
      success(`Search totals reset for ${selected.name}.`);
      setSelected(null);
      await mutate();
    } catch (err) {
      showError(err instanceof Error ? err.message : 'Could not reset search totals.');
      setSelected(null);
      await mutate();
    } finally { setBusy(false); }
  };

  if (!data?.length && !error) return null;
  return <Card>
    <CardHeader><TabHeading icon={faMagnifyingGlass} title="Keep Searching" description="Search activity across your Arr apps." /></CardHeader>
    <CardContent>
      {error ? <p className="text-sm text-destructive">Couldn’t load Keep Searching activity.</p> : <div className="dashboard-health-grid">
        {data?.map(row => {
          const status = health?.find(item => item.id === row.app_id)?.status ?? 'unchecked';
          const statusLabel = status === 'unchecked' ? 'Unknown' : status === 'online' ? 'Online' : status === 'offline' ? 'Offline' : 'Disabled';
          const state = row.state === 'running' ? 'Searching now' : row.state === 'paused' ? 'Paused' : row.state === 'off' ? 'Off' : row.next_run_at ? `Next run in ${keepSearchingCountdown(row.next_run_at, now)}` : 'Scheduled';
          return <div key={row.app_id} className="dashboard-health-tile flex-col">
            <div className="flex w-full items-center gap-3">
              <ArrIcon kind={row.kind} />
              <div className="dashboard-health-body"><div className="dashboard-health-name"><Link {...arrAppPageLink(arrAppSlugById(apps, row.app_id))} className="truncate font-semibold hover:underline">{row.name}</Link><span className="dashboard-health-status" data-status={status}>{statusLabel}</span></div><span className="text-xs text-muted-foreground">{row.kind === 'radarr' ? 'Radarr' : 'Sonarr'}</span></div>
            </div>
            <div className="w-full space-y-2 text-sm">
              <div className="flex justify-between gap-2"><span className="text-muted-foreground" title="Searches from completed runs, counted by the run's starting UTC hour.">Searches this hour</span><span className="font-medium">{row.hourly_used} / {row.hourly_cap}</span></div>
              <div className="h-2 overflow-hidden rounded-full bg-muted" role="progressbar" aria-label={`Searches this hour for ${row.name}`} aria-valuemin={0} aria-valuemax={row.hourly_cap} aria-valuenow={Math.min(row.hourly_used,row.hourly_cap)}><div className="h-full rounded-full bg-primary" style={{width:`${Math.min(100, row.hourly_used / row.hourly_cap * 100)}%`}} /></div>
            </div>
            <div className="grid w-full grid-cols-2 gap-3 text-sm"><div><p className="text-xl font-semibold">{row.missing_total.toLocaleString()}</p><p className="text-muted-foreground">Missing searches</p></div><div><p className="text-xl font-semibold">{row.upgrade_total.toLocaleString()}</p><p className="text-muted-foreground">Upgrade searches</p></div></div>
            <p className="text-xs text-muted-foreground">Totals since {formatTimestamp(row.since_at, 'date')} · Completed runs</p>
            <div className="flex w-full items-center justify-between gap-2 border-t pt-3"><span className="text-sm text-muted-foreground">{state}</span><Button type="button" variant="outline" size="sm" disabled={!row.reset_allowed || busy} title={!row.reset_allowed ? 'Wait until the current run finishes' : 'Reset displayed totals'} onClick={() => setSelected(row)}><FontAwesomeIcon icon={faRotate} />Reset</Button></div>
          </div>;
        })}
      </div>}
    </CardContent>
    <ConfirmAction open={selected !== null} onOpenChange={open => { if (!open) setSelected(null); }} title={`Reset ${selected?.name ?? 'app'} totals?`} confirmLabel="Reset totals" busy={busy} onConfirm={() => void reset()}>
      This resets the displayed missing and upgrade search totals. The hourly search limit and run history stay unchanged.
    </ConfirmAction>
  </Card>;
};
