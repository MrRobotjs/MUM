import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { releaseChannel } from '../tools/release/docker-channels.mjs';

test('stable promotion follows GitHub latest rather than an older release', () => {
  assert.equal(releaseChannel({ id: 3, prerelease: false }, { id: 3 }, []), 'latest');
  assert.equal(releaseChannel({ id: 2, prerelease: false }, { id: 3 }, []), null);
});

test('prerelease promotion follows the most recently published prerelease', () => {
  const old = { id: 1, prerelease: true, draft: false, published_at: '2026-01-01T00:00:00Z' };
  const recent = { id: 2, prerelease: true, draft: false, published_at: '2026-02-01T00:00:00Z' };
  assert.equal(releaseChannel(recent, null, [old, recent]), 'beta');
  assert.equal(releaseChannel(old, null, [old, recent]), null);
  assert.equal(releaseChannel(old, null, [old, { ...recent, draft: true }]), 'beta');
});

test('refuses incomplete release metadata', () => {
  assert.throws(() => releaseChannel({ id: 1, prerelease: false }, null, []));
  assert.throws(() => releaseChannel({ id: 1, prerelease: true }, null, []));
});

test('workflow helper reads the release event and paginated GitHub response', t => {
  const directory = mkdtempSync(join(tmpdir(), 'mum-release-'));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  const event = join(directory, 'event.json'), data = join(directory, 'releases.json');
  const release = { id: 2, prerelease: true, draft: false, published_at: '2026-02-01T00:00:00Z' };
  writeFileSync(event, JSON.stringify({ release }));
  writeFileSync(data, JSON.stringify([[release]]));
  const run = spawnSync(process.execPath, ['tools/release/docker-channels.mjs', data], { env: { ...process.env, GITHUB_EVENT_PATH: event }, encoding: 'utf8' });
  assert.equal(run.status, 0, run.stderr);
  assert.equal(run.stdout, 'beta');
});
