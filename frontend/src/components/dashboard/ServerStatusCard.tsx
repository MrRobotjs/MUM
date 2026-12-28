import { appLinks, arrAppPageLink } from '../../router/appLinks';
import { serverNicknameSlug } from '../../lib/serverNickname';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { useEffect, useState } from 'react'
import useSWR from 'swr';
import { formatInDisplayZone, type DisplayValues } from '../../lib/accountDisplay';
import { dayStatus, readUptimeSummary, recentSegments, UPTIME_BAR_CLASSES, type UptimeSummaryHour } from '../../lib/serverUptime';
import { subscribeToChannel } from '../../lib/realtimeSocket';
import { Link } from '@tanstack/react-router';
import { Button } from '@/components/ui/button';
import { useDashboardData, fetchServerHealth, fetchIntegrationHealth, type ServerHealth, type ServerHealthStatus, type ServerHealthSummary } from '../../lib/dashboard';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faRotate, faHeartPulse } from '@fortawesome/free-solid-svg-icons';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Spinner } from '@/components/ui/spinner'
import { useAlerts } from '@/contexts';
import { useAuth } from '@/contexts/AuthContext';
import { useServers } from '@/hooks/useServers';
import { useArrApps } from '@/hooks/useArrApps';
import { arrAppSlugById } from '@/lib/arrApps';
import { serverColorStyle } from '@/lib/serverColor';
import { ServiceSettingIcon, TabHeading } from '../users/AccountSettings';
import { ArrIcon } from '../arrApps/ArrMark';
import './ServerHealth.css';

type ServerStatusResponse = {
  data: { summary: ServerHealthSummary; servers: ServerHealth[] };
  meta: { generated_at: string };
};

const statusLabels: Record<ServerHealthStatus, string> = { online: 'Online', offline: 'Offline', disabled: 'Disabled', unchecked: 'Not checked' };
const chipOrder: ServerHealthStatus[] = ['online', 'offline', 'disabled', 'unchecked'];

const StatusPill = ({ status, children }: { status: ServerHealthStatus; children: string }) => (
  <span className="dashboard-health-status" data-status={status}>{children}</span>
);

// The last 24 hours as twelve two-hour segments, coloured like the Uptime
// page's bars. The tile is a link, so the segments are not controls; the
// summary is read out instead.
const MiniUptime = ({ hours, now, settings }: { hours: UptimeSummaryHour[]; now: string; settings: DisplayValues | undefined }) => {
  const segments = recentSegments(hours, now);
  let checks = 0, up = 0;
  for (const h of hours) { checks += h.checks; up += h.up; }
  const label = checks ? `Last 24 hours: ${Math.round((up * 1000) / checks) / 10}% uptime` : 'Last 24 hours: no data';
  const hour = (at: string) => formatInDisplayZone(at, settings, { hour: 'numeric' });
  return (
    <div className="mt-2 flex h-2.5 gap-0.5" role="img" aria-label={label}>
      {segments.map(s => (
        <span key={s.from} title={`${hour(s.from)}–${hour(s.to)}: ${s.pct === null ? 'no data' : `${s.pct}% uptime`}`}
          className={`min-w-0 flex-1 rounded-xs ${UPTIME_BAR_CLASSES[dayStatus(s.pct)]}`} />
      ))}
    </div>
  );
};

// The dashboard's Server Health card: a summary, then one tile per server
// with its logo, status and a bar of its last 24 hours. A tile opens the server.
export const ServerStatusCard = () => {
  const { hasPermission } = useAuth();
  const canSeeArrApps = hasPermission('view_arr_apps');
  const { servers: colorServers } = useServers();
  // MUM checks servers in the background and announces changes; the card
  // also re-reads every 30 seconds, and the uptime bars every minute.
  const { data, loading, error, mutate } = useDashboardData<ServerStatusResponse>('dashboard:server-health', () => fetchServerHealth(), 30_000, 'view_media_servers');
  const { data: integrations, loading: integrationsLoading, error: integrationsError, mutate: mutateIntegrations } = useDashboardData('dashboard:integration-health', () => fetchIntegrationHealth(), 30_000, 'view_arr_apps');
  const { data: uptime, mutate: mutateUptime } = useSWR('dashboard:server-uptime', () => readUptimeSummary(), { refreshInterval: 60_000 });
  const { apps: arrApps } = useArrApps((integrations?.length ?? 0) > 0);
  const { success, error: showError } = useAlerts();
  const { formatTimestamp, current: display } = useAccountDisplay();
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [lastUpdatedAt, setLastUpdatedAt] = useState<string | null>(null);

  const summary = data?.data.summary;
  const servers = data?.data.servers ?? [];
  const generatedAt = data?.meta?.generated_at ?? null;

  useEffect(() => {
    if (generatedAt) setLastUpdatedAt(generatedAt);
  }, [generatedAt]);

  useEffect(() => subscribeToChannel('system.server_health', envelope => {
    if (envelope.type === 'ServerHealth') { void mutate(); void mutateUptime(); void mutateIntegrations(); }
  }), [mutate, mutateUptime, mutateIntegrations]);

  const handleRefresh = async () => {
    if (isRefreshing) return;
    const startedAt = performance.now();
    setIsRefreshing(true);
    try {
      // An explicit refresh probes each active server before re-reading stored status.
      const [refreshed] = await Promise.all([mutate(fetchServerHealth(true), { revalidate: false }), canSeeArrApps ? mutateIntegrations(fetchIntegrationHealth(true), { revalidate: false }) : undefined]);
      void mutateUptime();
      const refreshedAt = (refreshed as ServerStatusResponse | undefined)?.meta?.generated_at ?? generatedAt;
      if (refreshedAt) setLastUpdatedAt(refreshedAt);
      if (performance.now() - startedAt > 800) success('Server health updated');
    } catch {
      showError('Refresh failed. Try again.');
    } finally {
      setIsRefreshing(false);
    }
  };

  const updated = lastUpdatedAt ? `updated ${formatTimestamp(lastUpdatedAt, 'time', 'Unknown')}` : 'not refreshed yet';
  const description = loading ? 'Reading server status…'
    : summary && summary.total_servers > 0 ? `${summary.online} of ${summary.total_servers} server${summary.total_servers === 1 ? '' : 's'} online · ${updated}`
    : 'No media servers yet';
  const now = new Date().toISOString();

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <TabHeading icon={faHeartPulse} title="Server Health" description={description} />
          <Button variant="outline" size="sm" onClick={handleRefresh} disabled={isRefreshing || loading}>
            {isRefreshing ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faRotate} />}
            {isRefreshing ? 'Checking…' : 'Check now'}
          </Button>
        </div>
      </CardHeader>
      <CardContent>
          <div className="space-y-5">
        {loading ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner className="h-4 w-4 text-primary" />
            Loading server status…
          </div>
        ) : error ? (
          <div className="rounded-lg border border-destructive/50 bg-destructive/10 p-4 text-sm text-destructive">
            Failed to load server status: {error}
          </div>
        ) : summary && servers.length > 0 ? <>
            <div className="dashboard-health-chips" aria-label="Server status summary">
              {chipOrder.filter(status => summary[status] > 0).map(status => (
                <StatusPill key={status} status={status}>{`${summary[status]} ${statusLabels[status].toLowerCase()}`}</StatusPill>
              ))}
            </div>
            <div className="dashboard-health-grid">
              {servers.map(server => (
                <Link key={server.id} {...appLinks.server(`${server.service_type}/${serverNicknameSlug(server.name)}`)} style={serverColorStyle(server.service_type, colorServers.find(item => item.id === server.id)?.color)} className="dashboard-health-tile"
                  aria-label={`${server.name}: ${statusLabels[server.status]}`}>
                  <ServiceSettingIcon serviceType={server.service_type} />
                  <div className="dashboard-health-body">
                    <div className="dashboard-health-name">
                      <span>{server.name}</span>
                      <StatusPill status={server.status}>{statusLabels[server.status]}</StatusPill>
                    </div>
                    <MiniUptime hours={uptime?.get(server.id) ?? []} now={now} settings={display?.display} />
                  </div>
                </Link>
              ))}
            </div>
            </> : <p className="text-sm text-muted-foreground">Add a media server to see its health here.</p>}
            {integrationsError ? <p className="text-sm text-destructive">Couldn’t load integration health.</p> : integrationsLoading ? <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading integrations…</div> : integrations && integrations.length > 0 ? <section className="space-y-3" aria-label="Integrations">
              <h3 className="text-sm font-semibold">Integrations</h3>
              <div className="dashboard-health-grid">
                {integrations.map(integration => <Link key={integration.id} {...arrAppPageLink(arrAppSlugById(arrApps, integration.id))} className="dashboard-health-tile" aria-label={`${integration.name}: ${integration.status === 'unchecked' ? 'Unknown' : statusLabels[integration.status]}`}>
                  <ArrIcon kind={integration.kind} />
                  <div className="dashboard-health-body">
                    <div className="dashboard-health-name"><span>{integration.name}</span><StatusPill status={integration.status}>{integration.status === 'unchecked' ? 'Unknown' : statusLabels[integration.status]}</StatusPill></div>
                    <MiniUptime hours={integration.hours ?? []} now={now} settings={display?.display} />
                  </div>
                </Link>)}
              </div>
            </section> : null}
          </div>
      </CardContent>
    </Card>
  );
};
