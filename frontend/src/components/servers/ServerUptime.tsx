import { useEffect, useMemo, useRef, useState } from 'react';
import useSWR from 'swr';
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faArrowDownLong, faBolt, faClock, faHeartPulse, faPlug, faSignal, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { formatInDisplayZone } from '../../lib/accountDisplay';
import { subscribeToChannel } from '../../lib/realtimeSocket';
import {
  barLabel,
  dayLabel,
  dayStatus,
  formatUptimeDuration,
  readServerUptime,
  UPTIME_EMPTY_NOTE,
  UPTIME_RANGES,
  uptimeRows,
  type UptimeDay,
  type UptimeRange,
  type UptimeRow,
} from '../../lib/serverUptime';
import { ChartCard, renderGraphsTooltipCard } from '../../pages/GraphsPage';
import { SettingIcon } from '../users/AccountSettings';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import '../dashboard/ServerHealth.css';

// A server's Uptime page: summary numbers for a range, 90 daily bars for the
// server and its WebSocket, a response-time chart and recent downtimes. It
// reads again when MUM announces a status change and once a minute.

const RANGE_LABELS: Record<UptimeRange, string> = { '24h': 'Last 24 hours', '7d': 'Last 7 days', '30d': 'Last 30 days' };
const BAR_CLASSES = {
  operational: 'bg-status-success',
  degraded: 'bg-status-warning',
  down: 'bg-destructive',
  none: 'bg-muted',
} as const;
const AVG_COLOR = 'var(--primary)';

function RangePicker({ value, onChange }: { value: UptimeRange; onChange: (range: UptimeRange) => void }) {
  return (
    <Select value={value} onValueChange={(next) => onChange(next as UptimeRange)}>
      <SelectTrigger className="w-40" aria-label="Range"><SelectValue /></SelectTrigger>
      <SelectContent>
        {UPTIME_RANGES.map((range) => <SelectItem key={range} value={range}>{RANGE_LABELS[range]}</SelectItem>)}
      </SelectContent>
    </Select>
  );
}

function SummaryTile({ icon, label, value, note }: { icon: typeof faClock; label: string; value: string; note: string }) {
  return (
    <div className="dashboard-health-tile dashboard-overview-tile">
      <SettingIcon className="bg-primary/20 text-primary"><FontAwesomeIcon icon={icon} className="size-4" /></SettingIcon>
      <div className="dashboard-health-body">
        <p className="text-xs uppercase tracking-wide text-muted-foreground">{label}</p>
        <p className="text-lg font-semibold">{value}</p>
        <span className="dashboard-health-note">{note}</span>
      </div>
    </div>
  );
}

// One row of daily bars; hovering or focusing a bar shows its details in the
// line under the row.
function StatusRow({ row }: { row: UptimeRow }) {
  const [focused, setFocused] = useState<UptimeDay | null>(null);
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-3">
        <h4 className="font-medium">{row.label}</h4>
        <span className="dashboard-health-status" data-status={row.badge.status}>{row.badge.label}</span>
      </div>
      <div className="flex h-9 gap-0.5" role="group" aria-label={`${row.label}: last 90 days`} onMouseLeave={() => setFocused(null)}>
        {row.days.map((day) => (
          <button
            key={day.day}
            type="button"
            aria-label={barLabel(day)}
            className={`min-w-0 flex-1 rounded-xs transition-opacity hover:opacity-75 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${BAR_CLASSES[dayStatus(day.pct)]}`}
            onMouseEnter={() => setFocused(day)}
            onFocus={() => setFocused(day)}
            onBlur={() => setFocused(null)}
          />
        ))}
      </div>
      <div className="flex items-center gap-3 text-xs text-muted-foreground" aria-live="polite">
        {focused ? (
          <span className="w-full text-center">
            {dayLabel(focused.day)} · {focused.pct === null ? 'No data' : `${focused.pct}% uptime · ${formatUptimeDuration(focused.downMinutes * 60)} down · ${focused.checks.toLocaleString()} ${row.key === 'server' ? 'checks' : 'minutes observed'}`}
          </span>
        ) : (
          <>
            <span>90 days ago</span>
            <span className="h-px flex-1 bg-border" />
            <span>{row.uptime === null ? 'No data' : `${row.uptime}% uptime`}</span>
            <span className="h-px flex-1 bg-border" />
            <span>Today</span>
          </>
        )}
      </div>
    </div>
  );
}

export function ServerUptime({ serverId }: { serverId: number }) {
  const [range, setRange] = useState<UptimeRange>('24h');
  const { formatTimestamp, current: display } = useAccountDisplay();
  const settings = display?.display;
  const { data, error, isLoading, mutate } = useSWR(['server-uptime', serverId, range] as const, ([, id, r]) => readServerUptime(id, r), { keepPreviousData: true, refreshInterval: 60_000 });
  const refresh = useRef(mutate);
  refresh.current = mutate;
  // Re-read shortly after MUM announces a status change.
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const stop = subscribeToChannel('system.server_health', (envelope) => {
      if (envelope.type !== 'ServerHealth') return;
      clearTimeout(timer);
      timer = setTimeout(() => void refresh.current(), 1000);
    });
    return () => { clearTimeout(timer); stop(); };
  }, []);

  const rows = useMemo(() => (data ? uptimeRows(data, settings, data.generatedAt) : []), [data, settings]);
  const points = useMemo(() => (data?.points ?? []).map((p) => ({ at: p.at, avg: p.responseAvgMs, max: p.responseMaxMs, checks: p.checks, up: p.up })), [data]);
  const tickFormat = (at: string) => formatInDisplayZone(at, settings, range === '24h' ? { hour: 'numeric', minute: '2-digit' } : { month: 'short', day: 'numeric' });
  const tooltip = ({ active, payload, label }: { active?: boolean; payload?: ReadonlyArray<any>; label?: string | number }) => {
    if (!active || !payload?.length) return null;
    const p = payload[0].payload as (typeof points)[number];
    const title = formatInDisplayZone(String(label ?? ''), settings, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
    return renderGraphsTooltipCard(title, [
      { key: 'avg', label: range === '24h' ? 'Response' : 'Average', value: p.avg === null ? 'Offline' : `${p.avg} ms`, dotColor: AVG_COLOR },
      ...(range === '24h' ? [] : [{ key: 'max', label: 'Slowest', value: p.max === null ? '—' : `${p.max} ms`, dotColor: 'var(--muted-foreground)' }]),
      { key: 'up', label: 'Checks passed', value: `${p.up} of ${p.checks}` },
    ]);
  };

  if (error && !data) {
    return <p className="text-sm text-destructive">Could not load uptime: {(error as Error).message}</p>;
  }
  const summary = data?.summary;
  const percent = (value: number | null | undefined) => (value === null || value === undefined ? '—' : `${value}%`);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">
          {data?.firstCheckAt ? `History since ${formatTimestamp(data.firstCheckAt, 'date')}` : UPTIME_EMPTY_NOTE}
        </p>
        <RangePicker value={range} onChange={setRange} />
      </div>

      <div className="dashboard-overview-grid">
        <SummaryTile icon={faSignal} label="Availability" value={percent(summary?.availability)} note={RANGE_LABELS[range]} />
        <SummaryTile icon={faBolt} label="Response time" value={summary?.responseAvgMs === null || summary?.responseAvgMs === undefined ? '—' : `${summary.responseAvgMs} ms`} note="Average" />
        <SummaryTile icon={faArrowDownLong} label="Downtimes" value={summary ? String(summary.downtimes) : '—'} note="Times the server was down" />
        <SummaryTile icon={faClock} label="Total downtime" value={summary ? formatUptimeDuration(summary.downtimeSeconds) : '—'} note="Server unreachable" />
        {data?.liveConnection && <SummaryTile icon={faPlug} label="WebSocket" value={percent(summary?.socketUptime)} note="Connected" />}
      </div>

      <ChartCard title="Status" description="Each bar is one day in your timezone." icon={faHeartPulse} loading={isLoading && !data} compact>
        <div className="space-y-6">
          {rows.map((row) => <StatusRow key={row.key} row={row} />)}
        </div>
      </ChartCard>

      <ChartCard title="Response time" description={`${RANGE_LABELS[range]}, in milliseconds.`} icon={faBolt} loading={isLoading && !data}>
        {points.some((p) => p.avg !== null) ? (
          <ResponsiveContainer width="100%" height={280}>
            <LineChart data={points} margin={{ top: 10, right: 20, left: 0, bottom: 0 }}>
              <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--border)" opacity={0.35} />
              <XAxis dataKey="at" tickFormatter={(at) => tickFormat(String(at))} tickLine={false} axisLine={false} tickMargin={6} tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }} minTickGap={32} />
              <YAxis tickFormatter={(v) => `${v}`} tickLine={false} axisLine={false} tickMargin={6} tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }} width={48} />
              <Tooltip content={tooltip} />
              {range !== '24h' && <Line type="monotone" dataKey="max" name="Slowest" stroke="var(--muted-foreground)" strokeOpacity={0.35} strokeWidth={1.5} dot={false} connectNulls={false} isAnimationActive={false} />}
              <Line type="monotone" dataKey="avg" name="Average" stroke={AVG_COLOR} strokeWidth={2} dot={false} connectNulls={false} isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        ) : (
          <p className="py-10 text-center text-sm text-muted-foreground">No response times in this range yet.</p>
        )}
      </ChartCard>

      <ChartCard title="Downtimes" description={`${RANGE_LABELS[range]}, newest first.`} icon={faTriangleExclamation} loading={isLoading && !data} compact>
        {data && data.downtimes.length > 0 ? (
          <ul className="divide-y divide-border">
            {data.downtimes.map((d) => (
              <li key={`${d.kind}-${d.startedAt}`} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-3 text-sm">
                <span className="dashboard-health-status" data-status="offline">{d.kind === 'server' ? 'Server' : 'WebSocket'}</span>
                <span className="min-w-0 flex-1">{formatTimestamp(d.startedAt)} → {d.endedAt ? formatTimestamp(d.endedAt) : <strong>Ongoing</strong>}</span>
                <span className="font-medium">{formatUptimeDuration(d.seconds)}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="py-6 text-center text-sm text-muted-foreground">No downtimes in this range.</p>
        )}
      </ChartCard>
    </div>
  );
}

export default ServerUptime;
