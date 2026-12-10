import { requestJson } from '../util/apiClient'

/** Whether the signed-in account gets request notifications. */
export const REQUEST_NOTIFICATIONS_PATH = '/api/account/request-notifications'

function parseSetting(value: unknown): boolean {
  const enabled = (value as { enabled?: unknown } | null)?.enabled
  if (typeof enabled !== 'boolean') throw Error('Invalid setting')
  return enabled
}

export async function fetchRequestNotifications(path: string): Promise<boolean> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseSetting(data)
}

/** Turns request notifications on or off; the change applies at once. */
export async function saveRequestNotifications(enabled: boolean): Promise<boolean> {
  const { data } = await requestJson<{ data: unknown }>(REQUEST_NOTIFICATIONS_PATH, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ enabled }) })
  return parseSetting(data)
}
