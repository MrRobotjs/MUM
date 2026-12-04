import { requestJson } from '../util/apiClient';
import { formatBytes, formatRate } from './plexResources';

// A Tofa server's own record of its host, read on demand: CPU, memory and
// network samples for a range, its disks, hardware transcoding and the
// machine. Answers are checked before use; readings Tofa leaves out are null.

export type HostRange = '1h' | '24h' | '7d' | '14d';
export const HOST_RANGES: { value: HostRange; label: string }[] = [
  { value: '1h', label: 'Last hour' },
  { value: '24h', label: 'Last 24 hours' },
  { value: '7d', label: 'Last 7 days' },
  { value: '14d', label: 'Last 14 days' },
];

export type HostSample = {
  at: string;
  cpuTotal: number; cpuServer: number; cpuTranscode: number;
  cpuPreview: number | null; cpuSkips: number | null; gpu: number | null;
  memUsed: number; memTotal: number; memServer: number;
  netRx: number; netTx: number;
  sessions: number; transcodes: number;
};
export type HostDisk = { label: string; filesystem: string; categories: string[]; total: number; used: number; available: number; bytesPerDay: number | null; daysUntilFull: number | null };
export type HostMetrics = {
  serverId: number;
  generatedAt: string;
  range: HostRange;
  resolutionSecs: number;
  host: { os: string; arch: string; deployment: string; version: string; cores: number; physicalCores: number | null; ram: number; uptimeSecs: number };
  disks: HostDisk[];
  acceleration: { mode: string; backend: string | null; sessionCap: number; sessionsInUse: number; devices: string[]; encoders: string[] };
  samples: HostSample[];
};

const fail = (): never => { throw new Error('Unexpected host metrics'); };
const record = (v: unknown): Record<string, unknown> => (v && typeof v === 'object' && !Array.isArray(v) ? v as Record<string, unknown> : fail());
const count = (v: unknown): number => (Number.isSafeInteger(v) && (v as number) >= 0 ? v as number : fail());
const number = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : fail());
const optionalNumber = (v: unknown): number | null => (v === null ? null : number(v));
const optionalCount = (v: unknown): number | null => (v === null ? null : count(v));
const text = (v: unknown): string => (typeof v === 'string' ? v : fail());
const optionalText = (v: unknown): string | null => (v === null ? null : text(v));
const texts = (v: unknown): string[] => (Array.isArray(v) ? v.map(text) : fail());
const time = (v: unknown): string => (typeof v === 'string' && Number.isFinite(Date.parse(v)) ? v : fail());

export function parseHostMetrics(value: unknown): HostMetrics {
  const v = record(value);
  if (!HOST_RANGES.some((r) => r.value === v.range)) fail();
  const h = record(v.host);
  const a = record(v.acceleration);
  return {
    serverId: count(v.server_id),
    generatedAt: time(v.generated_at),
    range: v.range as HostRange,
    resolutionSecs: count(v.resolution_secs),
    host: { os: text(h.os), arch: text(h.arch), deployment: text(h.deployment), version: text(h.version), cores: count(h.cores), physicalCores: optionalCount(h.physical_cores), ram: count(h.ram), uptimeSecs: count(h.uptime_secs) },
    disks: (Array.isArray(v.disks) ? v.disks : fail()).map((raw) => {
      const d = record(raw);
      return { label: text(d.label), filesystem: text(d.filesystem), categories: texts(d.categories), total: count(d.total), used: count(d.used), available: count(d.available),
        bytesPerDay: optionalNumber(d.bytes_per_day), daysUntilFull: optionalNumber(d.days_until_full) };
    }),
    acceleration: { mode: text(a.mode), backend: optionalText(a.backend), sessionCap: count(a.session_cap), sessionsInUse: count(a.sessions_in_use), devices: texts(a.devices), encoders: texts(a.encoders) },
    samples: (Array.isArray(v.samples) ? v.samples : fail()).map((raw) => {
      const s = record(raw);
      return {
        at: time(s.at), cpuTotal: number(s.cpu_total), cpuServer: number(s.cpu_server), cpuTranscode: number(s.cpu_transcode),
        cpuPreview: optionalNumber(s.cpu_preview), cpuSkips: optionalNumber(s.cpu_skips), gpu: optionalNumber(s.gpu),
        memUsed: count(s.mem_used), memTotal: count(s.mem_total), memServer: count(s.mem_server),
        netRx: count(s.net_rx), netTx: count(s.net_tx), sessions: count(s.sessions), transcodes: count(s.transcodes),
      };
    }),
  };
}

export async function readHostMetrics(serverId: number, range: HostRange): Promise<HostMetrics> {
  const { data } = await requestJson<{ data?: unknown }>(`/api/servers/${serverId}/statistics/host?range=${range}`, { retryAuthentication: false });
  return parseHostMetrics(data);
}

/** Whether any sample has a GPU reading; the GPU line shows only then. */
export const reportsGpu = (m: HostMetrics) => m.samples.some((s) => s.gpu !== null);

/** A disk's used share of its size, in percent. */
export const diskPercent = (d: { total: number; used: number }) => (d.total > 0 ? Math.round((d.used * 100) / d.total) : 0);

/** A disk's change per day: "grows 5.0 GB/day" or "shrinks 5.6 GB/day". */
export const formatDiskTrend = (bytesPerDay: number) => `${bytesPerDay < 0 ? 'shrinks' : 'grows'} ${formatBytes(Math.abs(bytesPerDay))}/day`;

/** A network speed given in bytes per second, shown in bits per second. */
export const formatNetworkRate = (bytesPerSecond: number) => formatRate((bytesPerSecond * 8) / 1000);
