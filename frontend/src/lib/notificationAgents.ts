import { requestJson } from '../util/apiClient'

/** Settings → Notifications: where MUM posts request notices outside the app. */
export const NOTIFICATION_AGENTS_PATH = '/api/settings/notifications'

export const CHANNEL_EVENTS = ['REQUEST_PENDING', 'REQUEST_APPROVED', 'REQUEST_DECLINED', 'REQUEST_AVAILABLE', 'REQUEST_FAILED'] as const
export type ChannelEvent = (typeof CHANNEL_EVENTS)[number]

export const CHANNEL_EVENT_LABELS: Record<ChannelEvent, { label: string; hint: string }> = {
  REQUEST_PENDING: { label: 'New requests', hint: 'Someone asks for a movie or show.' },
  REQUEST_APPROVED: { label: 'Approved', hint: 'A request is approved and sent to Radarr or Sonarr.' },
  REQUEST_DECLINED: { label: 'Declined', hint: 'A request is declined, with the reason given.' },
  REQUEST_AVAILABLE: { label: 'Ready to watch', hint: 'A requested title arrives in a library.' },
  REQUEST_FAILED: { label: 'Sending failed', hint: 'MUM couldn’t hand a request to Radarr or Sonarr.' },
}

const DELIVERY_TEXT: Record<string, string> = {
  SENT: 'Sent',
  RATE_LIMITED: 'Discord asked MUM to slow down',
  UNREACHABLE: 'Discord couldn’t be reached',
  DISCORD_ERROR: 'Discord had a problem',
  WEBHOOK_INVALID: 'Discord doesn’t recognise this webhook; it may have been deleted',
  REJECTED: 'Discord refused the message',
  UNCONFIRMED: 'The connection broke while sending, so it may not have arrived',
  QUEUE_FULL: 'Too many messages were waiting, so new ones were skipped',
}

export type DiscordAgent = {
  enabled: boolean
  hasWebhook: boolean
  username: string
  events: ChannelEvent[]
  revision: number
  lastDeliveryAt: string | null
  lastDelivery: { code: string; text: string; ok: boolean } | null
  queued: number
}

export type NotificationAgents = { discord: DiscordAgent; publicAddress: boolean }

const isEvent = (value: unknown): value is ChannelEvent => CHANNEL_EVENTS.includes(value as ChannelEvent)

export function parseNotificationAgents(value: unknown): NotificationAgents {
  const body = value as { discord?: Record<string, unknown>; public_address?: unknown } | null
  const d = body?.discord
  if (!d || typeof d.enabled !== 'boolean' || typeof d.has_webhook !== 'boolean' || !Array.isArray(d.events)
    || typeof d.revision !== 'number' || !Number.isSafeInteger(d.revision) || d.revision < 1 || typeof d.queued !== 'number') {
    throw Error('Invalid notification settings')
  }
  const code = typeof d.last_delivery_code === 'string' ? d.last_delivery_code : null
  return {
    discord: {
      enabled: d.enabled,
      hasWebhook: d.has_webhook,
      username: typeof d.username === 'string' ? d.username : '',
      events: CHANNEL_EVENTS.filter((event) => (d.events as unknown[]).some((e) => isEvent(e) && e === event)),
      revision: d.revision,
      lastDeliveryAt: typeof d.last_delivery_at === 'string' ? d.last_delivery_at : null,
      lastDelivery: code ? { code, text: DELIVERY_TEXT[code] ?? 'Unknown result', ok: code === 'SENT' } : null,
      queued: Math.max(0, Math.trunc(d.queued)),
    },
    publicAddress: body?.public_address === true,
  }
}

export async function fetchNotificationAgents(path: string): Promise<NotificationAgents> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseNotificationAgents(data)
}

// A Discord channel webhook address, as Discord shows it under the channel's
// Integrations → Webhooks.
const WEBHOOK = /^https:\/\/((canary|ptb)\.)?discord(app)?\.com\/api(\/v[0-9]{1,2})?\/webhooks\/[0-9]{15,25}\/[A-Za-z0-9_-]{30,100}\/?$/

export const validWebhook = (url: string) => WEBHOOK.test(url.trim())

export type DiscordAgentForm = { enabled: boolean; webhookUrl: string; username: string; events: ChannelEvent[] }

/** The form as saved, with an empty webhook field (the saved webhook stays). */
export const discordAgentForm = (agent: DiscordAgent): DiscordAgentForm => ({ enabled: agent.enabled, webhookUrl: '', username: agent.username, events: [...agent.events] })

export const discordAgentChanged = (form: DiscordAgentForm, agent: DiscordAgent) =>
  form.enabled !== agent.enabled || form.webhookUrl.trim() !== '' || form.username.trim() !== agent.username
  || form.events.length !== agent.events.length || form.events.some((event) => !agent.events.includes(event))

/** Saves the Discord agent. A blank webhook field keeps the saved webhook. */
export async function saveDiscordAgent(form: DiscordAgentForm, revision: number): Promise<void> {
  await requestJson(`${NOTIFICATION_AGENTS_PATH}/discord`, {
    method: 'PUT',
    retryAuthentication: false,
    body: JSON.stringify({
      revision,
      enabled: form.enabled,
      webhook_url: form.webhookUrl.trim(),
      username: form.username.trim(),
      events: CHANNEL_EVENTS.filter((event) => form.events.includes(event)),
    }),
  })
}

/** Posts a test message to the webhook in the field, or to the saved one. */
export async function testDiscordAgent(form: DiscordAgentForm): Promise<void> {
  await requestJson(`${NOTIFICATION_AGENTS_PATH}/discord/test`, {
    method: 'POST',
    retryAuthentication: false,
    body: JSON.stringify({ webhook_url: form.webhookUrl.trim(), username: form.username.trim() }),
  })
}
