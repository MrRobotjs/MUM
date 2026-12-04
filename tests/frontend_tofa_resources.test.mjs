import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The Tofa Resources page's adapter: host metrics are checked before use and
// readings Tofa leaves out stay empty.
const load = () => loadFrontend("export * from './src/lib/tofaResources'");

const answer = (extra = {}) => ({
  server_id: 7, generated_at: '2026-12-04T12:00:00.000000000Z', range: '1h', resolution_secs: 2,
  host: {os: 'Windows 11 Pro', arch: 'x86_64', deployment: 'native', version: '0.14.0', cores: 20, physical_cores: null, ram: 34118172672, uptime_secs: 3600},
  disks: [{label: 'Disk 1 · NTFS · Library', filesystem: 'NTFS', categories: ['Library'], total: 1000, used: 600, available: 400, bytes_per_day: 12.5, days_until_full: null}],
  acceleration: {mode: 'auto', backend: 'qsv', session_cap: 6, sessions_in_use: 1, devices: ['Intel UHD 770'], encoders: ['h264_qsv']},
  samples: [{at: '2026-12-04T11:59:58.000000000Z', cpu_total: 40.5, cpu_server: 2.5, cpu_transcode: 20, cpu_preview: null, cpu_skips: null, gpu: null,
    mem_used: 30, mem_total: 34, mem_server: 3, net_rx: 1000, net_tx: 2000, sessions: 2, transcodes: 1}],
  ...extra,
});

test('host metrics are checked before use', async () => {
  const m = await load();
  const parsed = m.parseHostMetrics(answer());
  assert.equal(parsed.host.cores, 20);
  assert.equal(parsed.host.physicalCores, null);
  assert.equal(parsed.samples[0].cpuPreview, null);
  assert.equal(parsed.samples[0].gpu, null);
  assert.equal(parsed.disks[0].daysUntilFull, null);
  assert.equal(parsed.acceleration.backend, 'qsv');
  for (const bad of [
    answer({range: '1y'}),
    answer({samples: [{...answer().samples[0], cpu_total: 'high'}]}),
    answer({disks: [{...answer().disks[0], used: -1}]}),
    answer({acceleration: {...answer().acceleration, devices: [1]}}),
    answer({host: null}),
  ]) assert.throws(() => m.parseHostMetrics(bad), /Unexpected host metrics/);
});

test('the GPU line shows only when Tofa reports it', async () => {
  const {parseHostMetrics, reportsGpu} = await load();
  assert.equal(reportsGpu(parseHostMetrics(answer())), false);
  assert.equal(reportsGpu(parseHostMetrics(answer({samples: [{...answer().samples[0], gpu: 12}]}))), true);
});

test('disk use is a share of its size', async () => {
  const {diskPercent} = await load();
  assert.equal(diskPercent({total: 1000, used: 600}), 60);
  assert.equal(diskPercent({total: 0, used: 0}), 0);
});

test('a disk that shrinks says so', async () => {
  const {formatDiskTrend} = await load();
  assert.equal(formatDiskTrend(5_000_000_000), 'grows 5.0 GB/day');
  assert.equal(formatDiskTrend(-5_611_222_784), 'shrinks 5.6 GB/day');
});

test('network speed reads in bits per second', async () => {
  const {formatNetworkRate} = await load();
  assert.equal(formatNetworkRate(125_000), '1.0 Mbps');
  assert.equal(formatNetworkRate(1000), '8 Kbps');
});

test('Resources is offered for Plex and Tofa servers', async () => {
  const m = await loadFrontend("export {serverPagesFor} from './src/components/layout/NavServers'", {mock: {filter: s => /pages\/GraphsPage$/.test(s), module: () => "export const ACTIVITY_GRAPH_SERVICES=new Set(['plex','tofa']);"}});
  const has = type => m.serverPagesFor(type).some(p => p.title === 'Resources');
  assert.deepEqual(['plex', 'tofa', 'jellyfin', 'emby', 'kavita'].map(has), [true, true, false, false, false]);
});
