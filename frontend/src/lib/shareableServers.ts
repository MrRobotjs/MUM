import { requestJson } from '../util/apiClient'

/** A media server as Invites and Subscriptions show it: what someone can be given there. */
export type ShareableServer = {
  id: number
  server_nickname: string
  service_type: string
  color: string
  is_active: boolean
  provider_enabled: boolean
  effective_active: boolean
  /** An invite can create accounts there. */
  takes_invites: boolean
  member_capacity: unknown
  libraries: { external_id: string; name: string; library_type: string }[]
}

export const SHAREABLE_SERVERS_PATH = '/api/shareable-servers'

export async function fetchShareableServers(): Promise<ShareableServer[]> {
  const { data } = await requestJson<{ data: ShareableServer[] }>(SHAREABLE_SERVERS_PATH)
  if (!Array.isArray(data) || !data.every((s) => Array.isArray(s?.libraries))) throw Error('Invalid server list')
  return data
}
