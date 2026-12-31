import { useState } from 'react';
import { faChartColumn } from '@fortawesome/free-solid-svg-icons';
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { useAdminApi } from '../../hooks/useAdminApi';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { ChartCard, GRAPH_REFRESH_MS, renderGraphsTooltipCard } from '../../pages/GraphsPage';
import { playHistoryColors } from '../../lib/playHistoryGraph';
import { formatInDisplayZone } from '../../lib/accountDisplay';

const series = [
  { key: 'page_views', label: 'Page views', color: playHistoryColors.music },
  { key: 'unique_visitors', label: 'Visitors', color: playHistoryColors.photos },
  { key: 'sign_ups_started', label: 'Started', color: playHistoryColors.tv },
  { key: 'sign_ups_completed', label: 'Completed', color: playHistoryColors.movies },
] as const;
type Metric = typeof series[number]['key'];
type Point = Record<Metric, number> & { period_start: string };
type Traffic = {
  traffic_interval: 'hour' | 'day' | 'month';
  traffic: Point[];
  unique_visitors: number;
  returning_visitors: number;
  converted_visitors: number;
};

const periods = [['24h', '24 hours'], ['7d', '7 days'], ['30d', '30 days'], ['all', 'All time']];

export function InviteTraffic({ inviteId }: { inviteId: number }) {
  const [period, setPeriod] = useState('7d');
  const [hovered, setHovered] = useState<Metric | null>(null);
  const { current, timeZone } = useAccountDisplay();
  const path = `/invitations/${inviteId}/traffic?include_archived=1&period=${period}&tz=${encodeURIComponent(timeZone ?? '')}`;
  const { data, loading, error } = useAdminApi<{ data: Traffic }>(path, Boolean(timeZone), GRAPH_REFRESH_MS);
  const report = error ? null : data?.data;
  const points = report?.traffic ?? [];
  const interval = report?.traffic_interval;
  const totals = (key: Metric) => key === 'unique_visitors' ? report?.unique_visitors ?? 0 :
    points.reduce((sum, p) => sum + p[key], 0);
  const conversion = report?.unique_visitors
    ? (report.converted_visitors / report.unique_visitors).toLocaleString(undefined, { style: 'percent', maximumFractionDigits: 1 }) : '—';
  const label = (date: string, full = false) => formatInDisplayZone(date, current?.display,
    interval === 'hour' ? { hour: 'numeric', hourCycle: current?.display.time_format === '12' ? 'h12' : 'h23',
      ...(full ? { month: 'short', day: 'numeric', timeZoneName: 'short' } : {}) }
      : interval === 'month' ? { month: 'short', year: 'numeric' }
      : { month: 'short', day: 'numeric', ...(full ? { year: 'numeric' } : {}) });
  const numbers: { key?: Metric; label: string; value: string; color?: string; about?: string }[] = [
    ...series.map(({ key, label, color }) => ({ key, label, value: totals(key).toLocaleString(), color })),
    { label: 'Returning visitors', value: (report?.returning_visitors ?? 0).toLocaleString(), about: 'Browsers seen at least 30 minutes apart, rounded to quarter hours' },
    { label: 'Conversion', value: conversion, about: 'Visitors who completed a sign-up started in this period' },
  ];
  const empty = !points.some(point => point.page_views || point.sign_ups_started);
  return (
    <ChartCard title="Invite traffic" icon={faChartColumn} compact loading={loading}
      description="Visitors are estimated by browser."
      actions={<Select value={period} onValueChange={setPeriod}>
        <SelectTrigger className="w-auto" aria-label="Traffic period"><SelectValue /></SelectTrigger>
        <SelectContent>{periods.map(([value, text]) => <SelectItem key={value} value={value}>{text}</SelectItem>)}</SelectContent>
      </Select>}>
      {/* The first four are also the key to the bars: pointing at one highlights it. */}
      {report && <dl className="mb-5 grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6" onMouseLeave={() => setHovered(null)}>
        {numbers.map(({ key, label, value, color, about }) => <div key={label} title={about} onMouseEnter={() => setHovered(key ?? null)}
          className="flex cursor-default flex-col justify-between gap-1 rounded-lg border bg-surface p-3 transition-opacity" style={{ opacity: hovered && hovered !== key ? 0.35 : 1 }}>
          <dt className="flex items-center gap-1.5 text-xs text-muted-foreground">{color ? <span aria-hidden className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: color }} /> : null}{label}</dt>
          <dd className="text-xl font-semibold">{value}</dd>
        </div>)}
      </dl>}
      <div className="relative h-56 w-full sm:h-72">
        {error || empty ? <div className="absolute inset-0 flex items-center justify-center text-sm text-muted-foreground">
          {error ? 'Invite traffic could not be loaded.' : loading ? null : 'No traffic recorded in this period.'}
        </div> :
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={points} margin={{ top: 10, right: 6, left: 4, bottom: 0 }} barGap={0} maxBarSize={32} onMouseLeave={() => setHovered(null)}>
              <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--border)" opacity={0.35} />
              <XAxis dataKey="period_start" tickLine={false} axisLine={false} tickMargin={8} minTickGap={12}
                tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }} tickFormatter={(date: string) => label(date)} />
              <YAxis tickLine={false} axisLine={false} tickMargin={6} width={36} tickCount={5} allowDecimals={false}
                tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }} />
              <Tooltip cursor={{ fill: 'var(--muted)', opacity: 0.4 }} content={({ active, payload }) => {
                const point = payload?.[0]?.payload as Point | undefined;
                return active && point ? renderGraphsTooltipCard(label(point.period_start, true), series.map(({ key, label, color }) =>
                  ({ key, label, value: String(point[key]), dotColor: color }))) : null;
              }} />
              {series.map(({ key, label, color }) => <Bar key={key} dataKey={key} name={label} isAnimationActive={false}
                fill={hovered && hovered !== key ? color + '59' : color} onMouseEnter={() => setHovered(key)} onMouseLeave={() => setHovered(null)} />)}
            </BarChart>
          </ResponsiveContainer>}
      </div>
    </ChartCard>
  );
}
