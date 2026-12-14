import { requestJson } from '../util/apiClient';
import { displayTimeZone, type DisplayValues } from './accountDisplay';

// A server's uptime history for the Uptime page. Answers are checked before
// use. The server sends hourly summaries and WebSocket states; this groups them
// into days in the viewer's display timezone, so a day matches their calendar.

export type UptimeRange = '24h' | '7d' | '30d';
export const UPTIME_RANGES: UptimeRange[] = ['24h', '7d', '30d'];

export type UptimeHour = { hour: string; checks: number; up: number; responseAvgMs: number | null; responseMaxMs: number | null };
export type SocketState = 'connected' | 'disconnected' | 'stopped';
export type SocketInterval = { state: SocketState; from: string; to: string | null };
export type UptimePoint = { at: string; checks: number; up: number; responseAvgMs: number | null; responseMaxMs: number | null };
export type UptimeDowntime = { kind: 'server' | 'websocket'; startedAt: string; endedAt: string | null; seconds: number };
export type ServerUptime = {
  serverId: number;
  generatedAt: string;
  range: UptimeRange;
  monitored: boolean;
  liveConnection: boolean;
  firstCheckAt: string | null;
  current: { online: boolean | null; checkedAt: string | null; socketState: SocketState | null };
  hours: UptimeHour[];
  socket: SocketInterval[];
  points: UptimePoint[];
  summary: { availability: number | null; responseAvgMs: number | null; downtimes: number; downtimeSeconds: number; socketUptime: number | null };
  downtimes: UptimeDowntime[];
};
/**
 * One day's bar: uptime percentage (null when nothing was observed). weight
 * is how much was observed (checks, or WebSocket seconds), for row totals.
 */
export type UptimeDay = { day: string; pct: number | null; checks: number; downMinutes: number; weight: number };

/** Day status thresholds, in percent. */
export const UPTIME_THRESHOLDS = { operational: 99.5, degraded: 90 } as const;
export type DayStatus = 'operational' | 'degraded' | 'down' | 'none';

/** The colour of a bar or segment for each status. */
export const UPTIME_BAR_CLASSES: Record<DayStatus, string> = {
  operational: 'bg-status-success',
  degraded: 'bg-status-warning',
  down: 'bg-destructive',
  none: 'bg-muted',
};

export function dayStatus(pct: number | null): DayStatus {
  if (pct === null) return 'none';
  if (pct >= UPTIME_THRESHOLDS.operational) return 'operational';
  if (pct >= UPTIME_THRESHOLDS.degraded) return 'degraded';
  return 'down';
}

const fail = (): never => { throw new Error('Unexpected uptime answer'); };
const record = (value: unknown): Record<string, unknown> => (value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : fail());
const count = (value: unknown): number => (Number.isSafeInteger(value) && (value as number) >= 0 ? value as number : fail());
const time = (value: unknown): string => (typeof value === 'string' && Number.isFinite(Date.parse(value)) ? value : fail());
const optionalTime = (value: unknown): string | null => (value === null ? null : time(value));
const optionalCount = (value: unknown): number | null => (value === null ? null : count(value));
const percent = (value: unknown): number | null => (value === null ? null : typeof value === 'number' && value >= 0 && value <= 100 ? value : fail());
const flag = (value: unknown): boolean => (typeof value === 'boolean' ? value : fail());
const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : fail());
const socketStates: SocketState[] = ['connected', 'disconnected', 'stopped'];
const socketState = (value: unknown): SocketState => (socketStates.includes(value as SocketState) ? value as SocketState : fail());

export function parseServerUptime(value: unknown): ServerUptime {
  const v = record(value);
  if (!UPTIME_RANGES.includes(v.range as UptimeRange)) fail();
  const current = record(v.current);
  const seen = new Set<string>();
  const hours = list(v.hours).map((raw) => {
    const h = record(raw);
    const at = time(h.hour);
    const checks = count(h.checks), up = count(h.up);
    if (up > checks || seen.has(at)) fail();
    seen.add(at);
    return { hour: at, checks, up, responseAvgMs: optionalCount(h.response_avg_ms), responseMaxMs: optionalCount(h.response_max_ms) };
  });
  const summary = record(v.summary);
  return {
    serverId: count(v.server_id),
    generatedAt: time(v.generated_at),
    range: v.range as UptimeRange,
    monitored: flag(v.monitored),
    liveConnection: flag(v.live_connection),
    firstCheckAt: optionalTime(v.first_check_at),
    current: {
      online: current.online === null ? null : flag(current.online),
      checkedAt: optionalTime(current.checked_at),
      socketState: current.socket_state === null ? null : socketState(current.socket_state),
    },
    hours,
    socket: list(v.socket).map((raw) => {
      const s = record(raw);
      return { state: socketState(s.state), from: time(s.from), to: optionalTime(s.to) };
    }),
    points: list(v.points).map((raw) => {
      const p = record(raw);
      const checks = count(p.checks), up = count(p.up);
      if (up > checks) fail();
      return { at: time(p.at), checks, up, responseAvgMs: optionalCount(p.response_avg_ms), responseMaxMs: optionalCount(p.response_max_ms) };
    }),
    summary: {
      availability: percent(summary.availability),
      responseAvgMs: optionalCount(summary.response_avg_ms),
      downtimes: count(summary.downtimes),
      downtimeSeconds: count(summary.downtime_seconds),
      socketUptime: percent(summary.socket_uptime),
    },
    downtimes: list(v.downtimes).map((raw) => {
      const d = record(raw);
      if (d.kind !== 'server' && d.kind !== 'websocket') fail();
      return { kind: d.kind as UptimeDowntime['kind'], startedAt: time(d.started_at), endedAt: optionalTime(d.ended_at), seconds: count(d.seconds) };
    }),
  };
}

export async function readServerUptime(serverId: number, range: UptimeRange): Promise<ServerUptime> {
  const { data } = await requestJson<{ data?: unknown }>(`/api/servers/${serverId}/uptime?range=${range}`);
  return parseServerUptime(data);
}

// dayKey is the calendar day (YYYY-MM-DD) a moment falls on in the zone.
function dayKeyFormatter(settings: DisplayValues | undefined): (at: number) => string {
  const format = new Intl.DateTimeFormat('en-CA', { timeZone: displayTimeZone(settings) ?? undefined, year: 'numeric', month: '2-digit', day: '2-digit' });
  return (at) => format.format(at);
}

// The last `days` calendar days ending today in the zone, oldest first.
function lastDays(dayKey: (at: number) => string, now: string, days: number): string[] {
  const [year, month, day] = dayKey(Date.parse(now)).split('-').map(Number);
  return Array.from({ length: days }, (_, i) => new Date(Date.UTC(year, month - 1, day - (days - 1 - i))).toISOString().slice(0, 10));
}

const round2 = (value: number) => Math.round(value * 100) / 100;

/** The server's daily bars: checks passed per day in the display timezone. */
export function uptimeDays(hours: UptimeHour[], settings: DisplayValues | undefined, now: string, days = 90): UptimeDay[] {
  const dayKey = dayKeyFormatter(settings);
  const totals = new Map<string, { checks: number; up: number }>();
  for (const h of hours) {
    const key = dayKey(Date.parse(h.hour));
    const t = totals.get(key) ?? { checks: 0, up: 0 };
    t.checks += h.checks;
    t.up += h.up;
    totals.set(key, t);
  }
  return lastDays(dayKey, now, days).map((day) => {
    const t = totals.get(day);
    if (!t || t.checks === 0) return { day, pct: null, checks: 0, downMinutes: 0, weight: 0 };
    return { day, pct: round2((t.up * 100) / t.checks), checks: t.checks, downMinutes: t.checks - t.up, weight: t.checks };
  });
}

const HOUR = 3_600_000;

/**
 * The WebSocket's daily bars: connected time out of observed time per day.
 * Stopped time (MUM not running) isn't observed. Intervals are split at UTC
 * hours, so a day in a half-hour zone is grouped to the nearest hour.
 */
export function socketDays(intervals: SocketInterval[], settings: DisplayValues | undefined, now: string, days = 90): UptimeDay[] {
  const dayKey = dayKeyFormatter(settings);
  const end = Date.parse(now);
  const totals = new Map<string, { connected: number; observed: number }>();
  for (const s of intervals) {
    if (s.state === 'stopped') continue;
    let from = Date.parse(s.from);
    const to = Math.min(s.to === null ? end : Date.parse(s.to), end);
    while (from < to) {
      const next = Math.min(Math.floor(from / HOUR) * HOUR + HOUR, to);
      const key = dayKey(from);
      const t = totals.get(key) ?? { connected: 0, observed: 0 };
      t.observed += next - from;
      if (s.state === 'connected') t.connected += next - from;
      totals.set(key, t);
      from = next;
    }
  }
  return lastDays(dayKey, now, days).map((day) => {
    const t = totals.get(day);
    if (!t || t.observed === 0) return { day, pct: null, checks: 0, downMinutes: 0, weight: 0 };
    return { day, pct: round2((t.connected * 100) / t.observed), checks: Math.round(t.observed / 60_000), downMinutes: Math.round((t.observed - t.connected) / 60_000), weight: t.observed / 1000 };
  });
}

/** A duration as "2 h 5 min", "45 min" or "30 s". */
export function formatUptimeDuration(seconds: number): string {
  if (seconds < 60) return `${Math.max(0, Math.round(seconds))} s`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes} min`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return minutes % 60 ? `${hours} h ${minutes % 60} min` : `${hours} h`;
  const d = Math.floor(hours / 24);
  return hours % 24 ? `${d} d ${hours % 24} h` : `${d} d`;
}

export const UPTIME_EMPTY_NOTE = 'History starts when MUM begins checking this server.';

/** A day key (YYYY-MM-DD) as "Dec 3, 2026". */
export function dayLabel(day: string): string {
  return new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' }).format(Date.parse(`${day}T12:00:00Z`));
}

/** A bar's accessible label: its day and uptime. */
export function barLabel(d: UptimeDay): string {
  return `${dayLabel(d.day)}: ${d.pct === null ? 'no data' : `${d.pct}% uptime`}`;
}

export type UptimeBadge = { status: 'online' | 'offline' | 'disabled' | 'unchecked'; label: 'Operational' | 'Down' | 'Not monitored' | 'No data' };
export type UptimeRow = { key: 'server' | 'websocket'; label: 'Server' | 'WebSocket'; days: UptimeDay[]; uptime: number | null; badge: UptimeBadge };

const NOT_MONITORED: UptimeBadge = { status: 'disabled', label: 'Not monitored' };
const NO_DATA: UptimeBadge = { status: 'unchecked', label: 'No data' };
const OPERATIONAL: UptimeBadge = { status: 'online', label: 'Operational' };
const DOWN: UptimeBadge = { status: 'offline', label: 'Down' };

// Uptime over the whole row, weighted by how much each day was observed.
function rowUptime(days: UptimeDay[]): number | null {
  let observed = 0, up = 0;
  for (const d of days) {
    if (d.pct === null) continue;
    observed += d.weight;
    up += (d.weight * d.pct) / 100;
  }
  return observed > 0 ? round2((up * 100) / observed) : null;
}

/**
 * The Status card's rows: the Server always, and the WebSocket where the
 * server keeps one. Each has 90 daily bars, its 90-day uptime and a badge for
 * its state now.
 */
export function uptimeRows(u: ServerUptime, settings: DisplayValues | undefined, now: string): UptimeRow[] {
  const serverDays = uptimeDays(u.hours, settings, now);
  const serverBadge = !u.monitored ? NOT_MONITORED : u.current.online === null ? NO_DATA : u.current.online ? OPERATIONAL : DOWN;
  const rows: UptimeRow[] = [{ key: 'server', label: 'Server', days: serverDays, uptime: rowUptime(serverDays), badge: serverBadge }];
  if (u.liveConnection) {
    const days = socketDays(u.socket, settings, now);
    const state = u.current.socketState;
    const badge = !u.monitored ? NOT_MONITORED : state === 'connected' ? OPERATIONAL : state === 'disconnected' ? DOWN : NO_DATA;
    rows.push({ key: 'websocket', label: 'WebSocket', days, uptime: rowUptime(days), badge });
  }
  return rows;
}

export type UptimeSummaryHour = { hour: string; checks: number; up: number };
export type UptimeSegment = { from: string; to: string; pct: number | null };

export function parseUptimeSummaryHours(value: unknown): UptimeSummaryHour[] {
  return list(value).map(h => {
    const r = record(h);
    const checks = count(r.checks), up = count(r.up);
    if (up > checks) fail();
    return { hour: time(r.hour), checks, up };
  });
}

/** Every server's hourly checks for the last day, by server ID. */
export function parseUptimeSummary(value: unknown): Map<number, UptimeSummaryHour[]> {
  const v = record(value);
  time(v.generated_at);
  const out = new Map<number, UptimeSummaryHour[]>();
  for (const raw of list(v.servers)) {
    const s = record(raw);
    out.set(count(s.server_id), parseUptimeSummaryHours(s.hours));
  }
  return out;
}

export async function readUptimeSummary(): Promise<Map<number, UptimeSummaryHour[]>> {
  const { data } = await requestJson<{ data?: unknown }>('/api/servers/uptime-summary');
  return parseUptimeSummary(data);
}

/**
 * The dashboard's mini bar: the last day in `segments` parts of `size`
 * hours, newest last; the newest ends with the current hour.
 */
export function recentSegments(hours: UptimeSummaryHour[], now: string, segments = 12, size = 2): UptimeSegment[] {
  const end = Math.floor(Date.parse(now) / HOUR) * HOUR + HOUR;
  return Array.from({ length: segments }, (_, i) => {
    const from = end - (segments - i) * size * HOUR;
    const to = from + size * HOUR;
    let checks = 0, up = 0;
    for (const h of hours) {
      const at = Date.parse(h.hour);
      if (at >= from && at < to) {
        checks += h.checks;
        up += h.up;
      }
    }
    return { from: new Date(from).toISOString(), to: new Date(to).toISOString(), pct: checks ? round2((up * 100) / checks) : null };
  });
}
