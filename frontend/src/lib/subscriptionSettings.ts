import { requestJson } from '../util/apiClient'

export type SubscriptionChoices = {
  enabled: boolean
  /** How many days someone keeps their access after a missed payment. */
  grace_days: number
  /** Ending a plan also removes someone from Plex who has nothing left there. */
  remove_from_plex: boolean
}
export type SubscriptionSettings = SubscriptionChoices & { revision: number }

export const GRACE_DAYS_MAX = 30
export const validGraceDays = (days: number) => Number.isInteger(days) && days >= 0 && days <= GRACE_DAYS_MAX

export const SUBSCRIPTION_SETTINGS_PATH = '/api/settings/subscriptions'

export function parseSubscriptionSettings(value: unknown): SubscriptionSettings {
  const v = value as SubscriptionSettings
  if (!v || typeof v.enabled !== 'boolean' || !validGraceDays(v.grace_days) || typeof v.remove_from_plex !== 'boolean' || !Number.isSafeInteger(v.revision) || v.revision < 1) throw Error('Invalid subscription settings')
  return { enabled: v.enabled, grace_days: v.grace_days, remove_from_plex: v.remove_from_plex, revision: v.revision }
}

export async function fetchSubscriptionSettings(path: string): Promise<SubscriptionSettings> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseSubscriptionSettings(data)
}

export async function saveSubscriptionSettings({ enabled, grace_days, remove_from_plex }: SubscriptionChoices, revision: number): Promise<void> {
  await requestJson(SUBSCRIPTION_SETTINGS_PATH, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision, enabled, grace_days, remove_from_plex }) })
}
