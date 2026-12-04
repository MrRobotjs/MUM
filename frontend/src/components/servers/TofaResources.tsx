import { useMemo, useState } from 'react';
import useSWR from 'swr';
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { faHardDrive, faMemory, faMicrochip, faNetworkWired, faServer, faVideo } from '@fortawesome/free-solid-svg-icons';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { formatInDisplayZone } from '../../lib/accountDisplay';
import { formatBytes } from '../../lib/plexResources';
import { formatUptimeDuration } from '../../lib/serverUptime';
import { diskPercent, formatDiskTrend, formatNetworkRate, HOST_RANGES, readHostMetrics, reportsGpu, type HostRange, type HostSample } from '../../lib/tofaResources';
import { ChartCard, renderGraphsTooltipCard } from '../../pages/GraphsPage';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';

// A Tofa server's Resources page: CPU, memory and network over a range from
// Tofa's own history, then its disks, hardware transcoding and host. The last
// hour refreshes every few seconds; longer ranges once a minute.

const CPU_LINES: { key: keyof HostSample; name: string; color: string }[] = [
  { key: 'cpuTotal', name: 'System', color: '#f1335e' },
  { key: 'cpuServer', name: 'Tofa', color: '#9ad186' },
  { key: 'cpuTranscode', name: 'Transcoding', color: '#f59e0b' },
  { key: 'cpuPreview', name: 'Previews', color: '#3b82f6' },
  { key: 'cpuSkips', name: 'Skip detection', color: '#bd86d1' },
  { key: 'gpu', name: 'GPU', color: '#33f1c5' },
];
const MEMORY_LINES: { key: keyof HostSample; name: string; color: string }[] = [
  { key: 'memUsed', name: 'System', color: '#bd86d1' },
  { key: 'memServer', name: 'Tofa', color: '#33f1c5' },
];
const NETWORK_LINES: { key: keyof HostSample; name: string; color: string }[] = [
  { key: 'netTx', name: 'Sent', color: '#3b82f6' },
  { key: 'netRx', name: 'Received', color: '#f59e0b' },
];
const AXIS = { tickLine: false, axisLine: false, tickMargin: 6, tick: { fill: 'var(--muted-foreground)', fontSize: 11 } } as const;

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-1.5 text-sm">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-right font-medium">{value}</dd>
    </div>
  );
}

export function TofaResources({ serverId }: { serverId: number }) {
  const [range, setRange] = useState<HostRange>('1h');
  const { current: display } = useAccountDisplay();
  const settings = display?.display;
  const { data, error, isLoading } = useSWR(['tofa-host-metrics', serverId, range] as const, ([, id, r]) => readHostMetrics(id, r),
    { keepPreviousData: true, refreshInterval: range === '1h' ? 5000 : 60_000 });
  // Samples aren't evenly spaced, so the charts place them by time.
  const samples = useMemo(() => (data?.samples ?? []).map((s) => ({ ...s, ms: Date.parse(s.at) })), [data]);
  // Optional lines show only when Tofa reports them.
  const cpuLines = useMemo(() => CPU_LINES.filter((l) => {
    if (l.key === 'gpu') return data ? reportsGpu(data) : false;
    if (l.key === 'cpuPreview' || l.key === 'cpuSkips') return samples.some((s) => s[l.key] !== null);
    return true;
  }), [samples, data]);
  const loading = isLoading && !data;
  const tick = (at: string) => formatInDisplayZone(at, settings, range === '1h' || range === '24h' ? { hour: 'numeric', minute: '2-digit' } : { month: 'short', day: 'numeric' });
  const title = (at: string) => formatInDisplayZone(at, settings, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', second: range === '1h' ? '2-digit' : undefined });

  const tooltip = (lines: typeof CPU_LINES, format: (v: number) => string, streams: boolean) =>
    ({ active, payload, label }: { active?: boolean; payload?: ReadonlyArray<any>; label?: string | number }) => {
      if (!active || !payload?.length) return null;
      const s = payload[0].payload as HostSample;
      const rows: { key: string; label: string; value: string; dotColor: string }[] = lines.filter((l) => s[l.key] !== null).map((l) => ({ key: l.key, label: l.name, value: format(Number(s[l.key])), dotColor: l.color }));
      if (streams) rows.push({ key: 'streams', label: 'Streams', value: `${s.sessions} (${s.transcodes} transcoding)`, dotColor: 'var(--muted-foreground)' });
      return renderGraphsTooltipCard(title(new Date(Number(label)).toISOString()), rows);
    };

  const chart = (lines: typeof CPU_LINES, format: (v: number) => string, yWidth: number, domain?: [number, number], streams = false) => (
    <ResponsiveContainer width="100%" height={280}>
      <LineChart data={samples} margin={{ top: 10, right: 20, left: 0, bottom: 0 }}>
        <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--border)" opacity={0.35} />
        <XAxis dataKey="ms" type="number" scale="time" domain={['dataMin', 'dataMax']} tickFormatter={(ms) => tick(new Date(Number(ms)).toISOString())} minTickGap={32} {...AXIS} />
        <YAxis domain={domain ?? [0, 'auto']} tickFormatter={(v) => format(Number(v))} width={yWidth} {...AXIS} />
        <Tooltip content={tooltip(lines, format, streams)} />
        {lines.map((l) => <Line key={l.key} type="monotone" dataKey={l.key} name={l.name} stroke={l.color} strokeWidth={2} dot={false} connectNulls={false} isAnimationActive={false} />)}
      </LineChart>
    </ResponsiveContainer>
  );

  if (error && !data) {
    return <p className="text-sm text-destructive">Could not load resources: {(error as Error).message}</p>;
  }
  const memTotal = samples[samples.length - 1]?.memTotal ?? data?.host.ram ?? 0;
  const acc = data?.acceleration;

  return (
    <div className="space-y-6">
      <div className="flex justify-end">
        <Select value={range} onValueChange={(next) => setRange(next as HostRange)}>
          <SelectTrigger className="w-44" aria-label="Range"><SelectValue /></SelectTrigger>
          <SelectContent>{HOST_RANGES.map((r) => <SelectItem key={r.value} value={r.value}>{r.label}</SelectItem>)}</SelectContent>
        </Select>
      </div>

      <ChartCard title="CPU" description="Share of the whole machine's processor. Hover a point to see streams at that moment." icon={faMicrochip} loading={loading}>
        {chart(cpuLines, (v) => `${Math.round(v)}%`, 44, [0, 100], true)}
      </ChartCard>
      <ChartCard title="Memory" description={`Memory in use${memTotal ? ` out of ${formatBytes(memTotal)}` : ''}.`} icon={faMemory} loading={loading}>
        {chart(MEMORY_LINES, formatBytes, 64, memTotal ? [0, memTotal] : undefined)}
      </ChartCard>
      <ChartCard title="Network" description="Data the machine sent and received." icon={faNetworkWired} loading={loading}>
        {chart(NETWORK_LINES, formatNetworkRate, 72)}
      </ChartCard>

      <div className="grid gap-6 lg:grid-cols-3">
        <ChartCard title="Disks" description="Space on each drive Tofa uses." icon={faHardDrive} loading={loading} compact>
          <ul className="space-y-4">
            {(data?.disks ?? []).map((d) => {
              const pct = diskPercent(d);
              return (
                <li key={d.label} className="space-y-1.5">
                  <div className="flex items-baseline justify-between gap-3 text-sm">
                    <span className="min-w-0 truncate font-medium">{d.label}</span>
                    <span className="shrink-0 text-muted-foreground">{formatBytes(d.available)} free</span>
                  </div>
                  <div className="h-2 overflow-hidden rounded-full bg-muted" role="img" aria-label={`${pct}% used`}>
                    <div className={`h-full rounded-full ${pct >= 90 ? 'bg-destructive' : pct >= 75 ? 'bg-status-warning' : 'bg-primary'}`} style={{ width: `${pct}%` }} />
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {formatBytes(d.used)} of {formatBytes(d.total)} used
                    {d.bytesPerDay ? ` · ${formatDiskTrend(d.bytesPerDay)}` : ''}
                    {d.daysUntilFull !== null ? ` · full in about ${Math.round(d.daysUntilFull)} days` : ''}
                  </p>
                </li>
              );
            })}
            {data && data.disks.length === 0 && <li className="text-sm text-muted-foreground">Tofa reports no disks.</li>}
          </ul>
        </ChartCard>
        <ChartCard title="Hardware transcoding" description="The GPU encoders Tofa can use." icon={faVideo} loading={loading} compact>
          {acc && (
            <dl className="divide-y divide-border">
              <Detail label="Mode" value={acc.mode} />
              <Detail label="Active backend" value={acc.backend ?? 'None'} />
              <Detail label="Sessions in use" value={`${acc.sessionsInUse} of ${acc.sessionCap}`} />
              <Detail label="Devices" value={acc.devices.join(', ') || 'None detected'} />
              <Detail label="Encoders" value={acc.encoders.join(', ') || 'None'} />
            </dl>
          )}
        </ChartCard>
        <ChartCard title="Host" description="The machine Tofa runs on." icon={faServer} loading={loading} compact>
          {data && (
            <dl className="divide-y divide-border">
              <Detail label="System" value={`${data.host.os} (${data.host.arch})`} />
              <Detail label="Processor" value={`${data.host.cores} threads${data.host.physicalCores ? `, ${data.host.physicalCores} cores` : ''}`} />
              <Detail label="Memory" value={formatBytes(data.host.ram)} />
              <Detail label="Runs as" value={data.host.deployment} />
              <Detail label="Tofa version" value={data.host.version} />
              <Detail label="Running for" value={formatUptimeDuration(data.host.uptimeSecs)} />
            </dl>
          )}
        </ChartCard>
      </div>
    </div>
  );
}

export default TofaResources;
