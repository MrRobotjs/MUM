import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { resolve } from 'node:path';

export function releaseChannel(release, latest, releases) {
  if (!Number.isSafeInteger(release?.id) || typeof release.prerelease !== 'boolean') throw new Error('Invalid release');
  if (!release.prerelease) {
    if (!Number.isSafeInteger(latest?.id)) throw new Error('Latest stable release is unavailable');
    return release.id === latest.id ? 'latest' : null;
  }
  if (!Array.isArray(releases)) throw new Error('Prereleases are unavailable');
  const candidates = releases.filter(item => item.prerelease === true && item.draft === false);
  if (!candidates.some(item => item.id === release.id)) throw new Error('Published prerelease is unavailable');
  for (const item of candidates) {
    if (!Number.isSafeInteger(item.id) || !Number.isFinite(Date.parse(item.published_at))) throw new Error('Invalid prerelease metadata');
  }
  candidates.sort((a, b) => Date.parse(b.published_at) - Date.parse(a.published_at) || b.id - a.id);
  return candidates[0].id === release.id ? 'beta' : null;
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const event = JSON.parse(readFileSync(process.env.GITHUB_EVENT_PATH, 'utf8'));
  const payload = JSON.parse(readFileSync(process.argv[2], 'utf8'));
  const channel = event.release.prerelease
    ? releaseChannel(event.release, null, payload.flat())
    : releaseChannel(event.release, payload, []);
  if (channel) process.stdout.write(channel);
}
