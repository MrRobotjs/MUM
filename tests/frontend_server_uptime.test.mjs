import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The Uptime page's adapter: answers are checked before use, hours are grouped
// into days in the viewer's display timezone, and the WebSocket's stopped time
// is not observed.
const load = () => loadFrontend("export * from './src/lib/serverUptime'");

const hour = (at, checks, up, avg = 100) => ({hour: at, checks, up, response_avg_ms: avg, response_max_ms: avg});
const answer = (extra = {}) => ({
  server_id: 3, generated_at: '2026-12-04T12:00:00.000000000Z', range: '24h', monitored: true, live_connection: true,
  first_check_at: '2026-12-01T00:00:00Z',
  current: {online: true, checked_at: '2026-12-04T11:59:00.000000000Z', socket_state: 'connected'},
  hours: [hour('2026-12-04T10:00:00Z', 60, 60)],
  socket: [{state: 'connected', from: '2026-12-04T10:00:00.000000000Z', to: null}],
  points: [{at: '2026-12-04T11:00:00.000000000Z', checks: 1, up: 1, response_avg_ms: 90, response_max_ms: 90}],
  summary: {availability: 100, response_avg_ms: 90, downtimes: 0, downtime_seconds: 0, socket_uptime: 100},
  downtimes: [],
  ...extra,
});

test('uptime answers are checked before use', async () => {
  const m = await load();
  const parsed = m.parseServerUptime(answer());
  assert.equal(parsed.liveConnection, true);
  assert.equal(parsed.hours[0].checks, 60);
  for (const bad of [
    answer({range: '1y'}),
    answer({hours: [hour('2026-12-04T10:00:00Z', -1, 0)]}),
    answer({hours: [hour('2026-12-04T10:00:00Z', 5, 6)]}),
    answer({hours: [hour('2026-12-04T10:00:00Z', 1, 1), hour('2026-12-04T10:00:00Z', 1, 1)]}),
    answer({socket: [{state: 'maybe', from: '2026-12-04T10:00:00Z', to: null}]}),
    answer({downtimes: [{kind: 'disk', started_at: '2026-12-04T10:00:00Z', ended_at: null, seconds: 5}]}),
  ]) assert.throws(() => m.parseServerUptime(bad), /Unexpected uptime/);
});

test('day status follows the thresholds', async () => {
  const {dayStatus, UPTIME_THRESHOLDS} = await load();
  assert.deepEqual(UPTIME_THRESHOLDS, {operational: 99.5, degraded: 90});
  assert.deepEqual([100, 99.5, 99.49, 90, 89.9, null].map(dayStatus), ['operational', 'operational', 'degraded', 'degraded', 'down', 'none']);
});

test('groups hours into days in the display timezone', async () => {
  const {uptimeDays} = await load();
  const tokyo = {mode: 'named', time_format: '24', time_zone: 'Asia/Tokyo'};
  const utc = {mode: 'utc', time_format: '24', time_zone: null};
  // 14:00Z is still Dec 3 in Tokyo (23:00); 15:00Z is Dec 4 there (00:00).
  const hours = [hour('2026-12-03T14:00:00Z', 60, 60), hour('2026-12-03T15:00:00Z', 60, 30)];
  const now = '2026-12-04T12:00:00.000Z';
  const inTokyo = uptimeDays(hours, tokyo, now, 3);
  assert.deepEqual(inTokyo.map(d => d.day), ['2026-12-02', '2026-12-03', '2026-12-04']);
  assert.deepEqual(inTokyo.map(d => d.pct), [null, 100, 50]);
  assert.equal(inTokyo[2].downMinutes, 30);
  const inUtc = uptimeDays(hours, utc, now, 3);
  assert.deepEqual(inUtc.map(d => d.pct), [null, 75, null]);
});

test('empty history gives a full row of no-data days', async () => {
  const {uptimeDays, socketDays} = await load();
  const utc = {mode: 'utc', time_format: '24', time_zone: null};
  const days = uptimeDays([], utc, '2026-12-04T12:00:00.000Z');
  assert.equal(days.length, 90);
  assert.ok(days.every(d => d.pct === null && d.checks === 0));
  assert.equal(socketDays([], utc, '2026-12-04T12:00:00.000Z').length, 90);
});

test('WebSocket days count stopped time as not observed', async () => {
  const {socketDays} = await load();
  const utc = {mode: 'utc', time_format: '24', time_zone: null};
  const intervals = [
    {state: 'connected', from: '2026-12-04T00:00:00Z', to: '2026-12-04T03:00:00Z'},
    {state: 'disconnected', from: '2026-12-04T03:00:00Z', to: '2026-12-04T04:00:00Z'},
    {state: 'stopped', from: '2026-12-04T04:00:00Z', to: '2026-12-04T10:00:00Z'},
    {state: 'connected', from: '2026-12-04T10:00:00Z', to: null},
  ];
  const [today] = socketDays(intervals, utc, '2026-12-04T12:00:00.000Z', 1);
  // Connected 3h + 2h, disconnected 1h; the 6 stopped hours don't count.
  assert.equal(today.day, '2026-12-04');
  assert.equal(today.pct, 83.33);
  assert.equal(today.downMinutes, 60);
});

test('the Server row always shows and the WebSocket row only where the server has one', async () => {
  const m = await load();
  const utc = {mode: 'utc', time_format: '24', time_zone: null};
  const now = '2026-12-04T12:00:00.000Z';
  const live = m.uptimeRows(m.parseServerUptime(answer()), utc, now);
  assert.deepEqual(live.map(r => r.label), ['Server', 'WebSocket']);
  assert.deepEqual(live.map(r => r.badge.label), ['Operational', 'Operational']);
  assert.equal(live[0].uptime, 100);
  const plain = m.uptimeRows(m.parseServerUptime(answer({live_connection: false, socket: [], current: {online: false, checked_at: null, socket_state: null}})), utc, now);
  assert.deepEqual(plain.map(r => [r.label, r.badge.label]), [['Server', 'Down']]);
  const off = m.uptimeRows(m.parseServerUptime(answer({monitored: false})), utc, now);
  assert.deepEqual(off.map(r => r.badge.label), ['Not monitored', 'Not monitored']);
  const fresh = m.uptimeRows(m.parseServerUptime(answer({hours: [], socket: [], first_check_at: null, current: {online: null, checked_at: null, socket_state: null}})), utc, now);
  assert.deepEqual(fresh.map(r => [r.badge.label, r.uptime]), [['No data', null], ['No data', null]]);
  assert.equal(m.UPTIME_EMPTY_NOTE, 'History starts when MUM begins checking this server.');
});

test('each bar is labelled with its day and uptime', async () => {
  const {barLabel} = await load();
  assert.equal(barLabel({day: '2026-12-03', pct: 100, checks: 1440, downMinutes: 0}), 'Dec 3, 2026: 100% uptime');
  assert.equal(barLabel({day: '2026-12-02', pct: null, checks: 0, downMinutes: 0}), 'Dec 2, 2026: no data');
});

test('every server type gets an Uptime page, listed last', async () => {
  const m = await loadFrontend("export {serverPagesFor} from './src/components/layout/NavServers'", {mock: {filter: s => /pages\/GraphsPage$/.test(s), module: () => "export const ACTIVITY_GRAPH_SERVICES=new Set(['plex']);"}});
  for (const type of ['plex', 'jellyfin', 'emby', 'audiobookshelf', 'kavita', 'komga', 'romm', 'tofa']) {
    const pages = m.serverPagesFor(type);
    assert.equal(pages.at(-1).title, 'Uptime', type);
    assert.equal(pages.at(-1).suffix, '/uptime');
  }
});

test('a WebSocket observed for under a minute still has a row uptime', async () => {
  const m = await load();
  const utc = {mode: 'utc', time_format: '24', time_zone: null};
  const u = m.parseServerUptime(answer({socket: [{state: 'connected', from: '2026-12-04T11:59:30.000Z', to: null}]}));
  const [, websocket] = m.uptimeRows(u, utc, '2026-12-04T12:00:00.000Z');
  assert.equal(websocket.uptime, 100);
});

test('the dashboard bar splits the last day into two-hour segments', async () => {
  const {recentSegments, parseUptimeSummary} = await load();
  const summary = parseUptimeSummary({generated_at: '2026-12-04T12:30:00.000Z', hours: 24, servers: [{server_id: 3, hours: [
    {hour: '2026-12-04T12:00:00Z', checks: 30, up: 30},
    {hour: '2026-12-04T11:00:00Z', checks: 60, up: 30},
    {hour: '2026-12-04T02:00:00Z', checks: 60, up: 60},
  ]}]});
  const segments = recentSegments(summary.get(3) ?? [], '2026-12-04T12:30:00.000Z');
  assert.equal(segments.length, 12);
  // The newest segment holds the current hour (12:00) and the one before it.
  assert.equal(segments[11].from, '2026-12-04T11:00:00.000Z');
  assert.equal(segments[11].to, '2026-12-04T13:00:00.000Z');
  assert.equal(segments[11].pct, 66.67);
  assert.equal(segments[6].pct, 100);
  assert.equal(segments[0].pct, null);
  assert.equal(recentSegments([], '2026-12-04T12:30:00.000Z').every(s => s.pct === null), true);
  assert.throws(() => parseUptimeSummary({generated_at: 'x', hours: 24, servers: []}), /Unexpected uptime/);
});
