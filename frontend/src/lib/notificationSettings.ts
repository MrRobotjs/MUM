import { requestJson } from '../util/apiClient'

/** What the signed-in account is told about, in MUM and on its devices. */
export const NOTIFICATION_SETTINGS_PATH = '/api/account/notification-settings'
const DEVICES_PATH = '/api/account/notification-devices'

const GROUPS = ['yours', 'review', 'administration'] as const
export type NotificationTopicGroup = typeof GROUPS[number]

export type NotificationTopic = {
  id: string
  group: NotificationTopicGroup
  inMum: boolean
  onDevices: boolean
  /** It can't be turned off in MUM, only on devices. */
  alwaysInMum: boolean
}

export type NotificationDevice = {
  id: number
  userAgent: string | null
  thisDevice: boolean
  createdAt: string
  lastUsedAt: string
}

export type NotificationSettings = {
  topics: NotificationTopic[]
  hideDetails: boolean
  devices: NotificationDevice[]
  /** What the browser needs to turn notifications on for this MUM. */
  deviceKey: string
}

export const TOPIC_GROUPS: { id: NotificationTopicGroup; title: string; description?: string }[] = [
  { id: 'yours', title: 'For you' },
  { id: 'review', title: 'Requests and issues you review', description: 'Shown because your role can review them' },
  { id: 'administration', title: 'Administration', description: 'Only administrators see these' },
]

/** Each topic's name and, when that isn't enough, what it covers. */
export const TOPIC_TEXT: Record<string, { title: string; description?: string }> = {
  request_approved: { title: 'Request approved' },
  request_declined: { title: 'Request declined' },
  request_available: { title: 'Ready to watch or listen to' },
  issue_updates: { title: 'Issues you reported or follow', description: 'Replies and status changes' },
  your_plan: { title: 'Your plan', description: 'Payment due, ending soon or ended' },
  sign_in_security: { title: 'Your sign-in security', description: 'Changes to your authenticator app, recovery codes used and wrong codes' },
  request_pending: { title: 'New request' },
  request_failed: { title: 'Request failed', description: 'An Arr app couldn’t take it' },
  issue_opened: { title: 'New issue' },
  issue_reply: { title: 'Replies on issues' },
  plans: { title: 'Plans', description: 'Started, not paid or ended' },
  payment_problems: { title: 'Payments and sign-ups that need you' },
  expired_accounts: { title: 'Accounts that expire' },
  backups: { title: 'Backup failed', description: 'Only the owner gets this' },
  server_status: { title: 'Server down or back up', description: 'A media server stops or starts answering' },
  invitation_used: { title: 'Invitation used', description: 'Someone joined with an invitation' },
}

const text = (v: unknown): v is string => typeof v === 'string' && v.length > 0
const date = (v: unknown): v is string => text(v) && Number.isFinite(Date.parse(v))
const flags = (v: Record<string, unknown>, ...names: string[]) => names.every(name => typeof v[name] === 'boolean')

export function parseNotificationSettings(value: unknown): NotificationSettings {
  const v = value as Record<string, unknown> | null
  if (!v || !Array.isArray(v.topics) || !Array.isArray(v.devices) || !flags(v, 'hide_details') || !text(v.device_key)) throw Error('Invalid notification settings')
  return {
    topics: v.topics.map((t: Record<string, unknown> | null) => {
      if (!t || !text(t.id) || !GROUPS.includes(t.group as NotificationTopicGroup) || !flags(t, 'in_mum', 'on_devices', 'always_in_mum')) throw Error('Invalid notification topic')
      return { id: t.id, group: t.group as NotificationTopicGroup, inMum: t.in_mum as boolean, onDevices: t.on_devices as boolean, alwaysInMum: t.always_in_mum as boolean }
    }),
    hideDetails: v.hide_details as boolean,
    devices: v.devices.map((d: Record<string, unknown> | null) => {
      if (!d || !Number.isSafeInteger(d.id) || d.user_agent !== null && typeof d.user_agent !== 'string' || !flags(d, 'this_device') || !date(d.created_at) || !date(d.last_used_at)) throw Error('Invalid device')
      return { id: d.id as number, userAgent: d.user_agent as string | null, thisDevice: d.this_device as boolean, createdAt: d.created_at, lastUsedAt: d.last_used_at }
    }),
    deviceKey: v.device_key,
  }
}

export async function fetchNotificationSettings(path = NOTIFICATION_SETTINGS_PATH): Promise<NotificationSettings> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseNotificationSettings(data)
}

export type NotificationSettingsChange = { topic?: NotificationTopic; hideDetails?: boolean }

export async function saveNotificationSettings({ topic, hideDetails }: NotificationSettingsChange): Promise<NotificationSettings> {
  const body = {
    ...(topic ? { topics: [{ id: topic.id, in_mum: topic.inMum, on_devices: topic.onDevices }] } : {}),
    ...(hideDetails === undefined ? {} : { hide_details: hideDetails }),
  }
  const { data } = await requestJson<{ data: unknown }>(NOTIFICATION_SETTINGS_PATH, { method: 'PUT', retryAuthentication: false, body: JSON.stringify(body) })
  return parseNotificationSettings(data)
}

/** The settings as they will be once the change is saved. */
export function withNotificationChange(settings: NotificationSettings, { topic, hideDetails }: NotificationSettingsChange): NotificationSettings {
  return {
    ...settings,
    topics: topic ? settings.topics.map(t => t.id === topic.id ? topic : t) : settings.topics,
    hideDetails: hideDetails ?? settings.hideDetails,
  }
}

export type DeviceSubscription = { endpoint: string; p256dh: string; auth: string }

/** Turns notifications on for this browser; renew only says it is still in use. */
export async function saveNotificationDevice(subscription: DeviceSubscription, renew: boolean): Promise<void> {
  await requestJson(DEVICES_PATH, { method: 'POST', retryAuthentication: false, body: JSON.stringify(renew ? { ...subscription, renew } : subscription) })
}

export async function removeNotificationDevice(id: number): Promise<void> {
  await requestJson(`${DEVICES_PATH}/${id}`, { method: 'DELETE', retryAuthentication: false })
}

export async function sendTestNotification(): Promise<void> {
  await requestJson(`${DEVICES_PATH}/test`, { method: 'POST', retryAuthentication: false })
}
