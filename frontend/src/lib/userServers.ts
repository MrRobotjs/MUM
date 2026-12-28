import { requestJson } from '../util/apiClient';

/** A media server as the Users screens know it: no address, key or state. */
export type UserServer = Readonly<{
  id: number;
  server_nickname: string;
  service_type: string;
  color: string;
  /** Both the server and its media service are on. */
  effective_active: boolean;
  /** What can be changed about its accounts, such as `users.libraries.update`. */
  capabilities: readonly string[];
}>;

/** A library someone can be given on a server. */
export type UserServerLibrary = Readonly<{ id: number; external_id: string; name: string; library_type: string }>;

export async function fetchUserServers(): Promise<readonly UserServer[]> {
  const { data } = await requestJson<{ data: unknown }>('/api/users/servers');
  if (!Array.isArray(data) || data.some((s) => !Number.isSafeInteger(s?.id) || typeof s.server_nickname !== 'string' || typeof s.service_type !== 'string'
    || typeof s.color !== 'string' || typeof s.effective_active !== 'boolean' || !Array.isArray(s.capabilities))) throw Error('Unexpected servers. Refresh the page.');
  return data as UserServer[];
}

export async function fetchUserServerLibraries(server: number | string): Promise<UserServerLibrary[]> {
  const { data } = await requestJson<{ data: unknown }>(`/api/users/servers/${server}/libraries`);
  if (!Array.isArray(data) || data.some((l) => !Number.isSafeInteger(l?.id) || typeof l.external_id !== 'string' || typeof l.name !== 'string')) throw Error('Unexpected libraries. Refresh the page.');
  return data as UserServerLibrary[];
}

/** What can be changed about accounts of each service, from the servers that are on. */
export function accountCapabilities(servers: readonly UserServer[]): Record<string, readonly string[]> {
  const held: Record<string, readonly string[]> = {};
  for (const server of servers) if (server.effective_active) held[server.service_type.toLowerCase()] = server.capabilities;
  return held;
}
