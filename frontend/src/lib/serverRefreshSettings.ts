import { requestJson } from '../util/apiClient';

/** How a server's users and libraries refresh on their own. */
export type RefreshSettings = {
  revision: number;
  server_revision: number;
  users_interval_hours: number;
  libraries_interval_hours: number;
  users_on_startup: boolean;
  libraries_on_startup: boolean;
  include_episodes_and_tracks: boolean;
};

export type JobScope = 'users' | 'libraries';

/** What the Edit dialog changes for one job. */
export type JobSettings = { interval_hours: number; on_startup: boolean; include_episodes_and_tracks: boolean };

export const validIntervalHours = (hours: number) => Number.isSafeInteger(hours) && hours >= 1 && hours <= 8760;

export function validRefreshSettings(v: unknown): v is RefreshSettings {
  const s = v as RefreshSettings;
  return Boolean(s && Number.isSafeInteger(s.revision) && s.revision > 0 && Number.isSafeInteger(s.server_revision) && s.server_revision >= 0
    && validIntervalHours(s.users_interval_hours) && validIntervalHours(s.libraries_interval_hours)
    && typeof s.users_on_startup === 'boolean' && typeof s.libraries_on_startup === 'boolean' && typeof s.include_episodes_and_tracks === 'boolean');
}

/** One job's part of the server's refresh settings. */
export function jobSettings(settings: RefreshSettings, scope: JobScope): JobSettings {
  return scope === 'users'
    ? { interval_hours: settings.users_interval_hours, on_startup: settings.users_on_startup, include_episodes_and_tracks: settings.include_episodes_and_tracks }
    : { interval_hours: settings.libraries_interval_hours, on_startup: settings.libraries_on_startup, include_episodes_and_tracks: settings.include_episodes_and_tracks };
}

/** The server's refresh settings with one job's part changed; the other job's stay as they are. */
export function withJobSettings(settings: RefreshSettings, scope: JobScope, job: JobSettings): RefreshSettings {
  return scope === 'users'
    ? { ...settings, users_interval_hours: job.interval_hours, users_on_startup: job.on_startup }
    : { ...settings, libraries_interval_hours: job.interval_hours, libraries_on_startup: job.on_startup, include_episodes_and_tracks: job.include_episodes_and_tracks };
}

export async function fetchRefreshSettings(server: number): Promise<RefreshSettings> {
  const { data } = await requestJson<{ data: unknown }>(`/api/servers/${server}/refresh-settings`, { retryAuthentication: false });
  if (!validRefreshSettings(data)) throw new Error('Refresh settings unavailable');
  return data;
}

export async function saveRefreshSettings(server: number, settings: RefreshSettings): Promise<void> {
  await requestJson(`/api/servers/${server}/refresh-settings`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify(settings) });
}
