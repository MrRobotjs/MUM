import { requestJson } from '../util/apiClient'

/** Settings → Destinations: the destinations that post MUM's events outside the app. */
export const DESTINATIONS_PATH = '/api/settings/destinations'

export type NotificationTrigger = {
  id: string
  group: string
  label: string
  note: string
  parameters: string[]
  fields: string[]
  /** Which servers can send it: those that report playback, any server, or none (not tied to a server). */
  servers: TriggerServers
  defaultTitle: string
  defaultMessage: string
}

/** A name in {braces} that a trigger's title and message can use. */
export type NotificationParameter = { name: string; group: string; description: string; note: string }

export type TriggerServers = 'playback' | 'any' | ''
/** A media server an destination can listen to. */
export type DestinationServer = { id: number; name: string; serviceType: string; color: string | null; playback: boolean }

export type ConditionOption = { value: string; label: string }
export type ConditionField = { id: string; label: string; text: boolean; options: ConditionOption[] | null }
export type ConditionOperator = 'is' | 'is_not' | 'contains'
export type DestinationCondition = { field: string; operator: ConditionOperator; value: string; label: string | null }
export type DestinationTrigger = { trigger: string; title: string | null; message: string | null }

export type PosterSize = 'off' | 'small' | 'large'
export type TitleLink = 'none' | 'info'
const POSTER_SIZES: PosterSize[] = ['off', 'small', 'large']
const TITLE_LINKS: TitleLink[] = ['none', 'info']
/** What a destination's messages show about a title. */
export type InfoCard = { poster: PosterSize; summary: boolean; titleLink: TitleLink }

export type Destination = InfoCard & {
  id: number
  type: 'discord'
  name: string
  enabled: boolean
  matchAll: boolean
  allServers: boolean
  serviceTypes: string[] // types whose every server it hears
  servers: number[]
  hasWebhook: boolean
  username: string
  avatarUrl: string
  colour: number
  revision: number
  lastDeliveryAt: string | null
  lastDelivery: { code: string; text: string; ok: boolean } | null
  queued: number
  triggers: DestinationTrigger[]
  savedTexts: DestinationTrigger[] // text kept for triggers that are off
  conditions: DestinationCondition[]
}

export type DestinationSettings = {
  destinations: Destination[]
  triggers: NotificationTrigger[]
  parameters: NotificationParameter[]
  servers: DestinationServer[]
  conditionFields: ConditionField[]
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

const OPERATORS: ConditionOperator[] = ['is', 'is_not', 'contains']
export const OPERATOR_LABELS: Record<ConditionOperator, string> = { is: 'is', is_not: 'is not', contains: 'contains' }

type Json = Record<string, unknown>
const isObject = (value: unknown): value is Json => typeof value === 'object' && value !== null && !Array.isArray(value)
const isText = (value: unknown): value is string => typeof value === 'string'
const textList = (value: unknown): string[] | null => (Array.isArray(value) && value.every(isText) ? value : null)
const invalid = (): never => { throw Error('Invalid notification settings') }

function parseTrigger(value: unknown): NotificationTrigger {
  if (!isObject(value) || !isText(value.id) || !isText(value.group) || !isText(value.label) || !isText(value.default_title) || !isText(value.default_message)) return invalid()
  const parameters = textList(value.parameters), fields = textList(value.fields)
  if (!parameters || !fields) return invalid()
  const servers: TriggerServers = value.servers === 'playback' || value.servers === 'any' ? value.servers : ''
  return { id: value.id, group: value.group, label: value.label, note: isText(value.note) ? value.note : '', parameters, fields, servers, defaultTitle: value.default_title, defaultMessage: value.default_message }
}

function parseParameter(value: unknown): NotificationParameter {
  if (!isObject(value) || !isText(value.name) || !isText(value.group) || !isText(value.description)) return invalid()
  return { name: value.name, group: value.group, description: value.description, note: isText(value.note) ? value.note : '' }
}

function parseField(value: unknown): ConditionField {
  if (!isObject(value) || !isText(value.id) || !isText(value.label)) return invalid()
  let options: ConditionOption[] | null = null
  if (value.options !== undefined) {
    if (!Array.isArray(value.options)) return invalid()
    options = value.options.map((o) => (isObject(o) && isText(o.value) && isText(o.label) ? { value: o.value, label: o.label } : invalid()))
  }
  return { id: value.id, label: value.label, text: value.text === true, options }
}

function parseServer(value: unknown): DestinationServer {
  if (!isObject(value) || !Number.isSafeInteger(value.id) || !isText(value.name) || !isText(value.service_type)) return invalid()
  return { id: value.id as number, name: value.name, serviceType: value.service_type, color: isText(value.color) && value.color ? value.color : null, playback: value.playback === true }
}

const serverIds = (value: unknown): number[] =>
  (Array.isArray(value) && value.every((id) => Number.isSafeInteger(id) && id > 0) ? value as number[] : invalid())

function parseTexts(value: unknown[], known: Set<string>): DestinationTrigger[] {
  const texts = value.map((t) => (isObject(t) && isText(t.trigger) && (t.title === null || isText(t.title)) && (t.message === null || isText(t.message))
    ? { trigger: t.trigger, title: t.title as string | null, message: t.message as string | null } : invalid()))
  // Triggers this version doesn't know are left out.
  return texts.filter((t) => known.has(t.trigger))
}

function parseDestination(value: unknown, known: Set<string>): Destination {
  const a = value as Json
  if (!isObject(a) || a.type !== 'discord' || !Number.isSafeInteger(a.id) || !isText(a.name) || typeof a.enabled !== 'boolean' || typeof a.match_all !== 'boolean'
    || typeof a.has_webhook !== 'boolean' || !Number.isSafeInteger(a.colour) || !Number.isSafeInteger(a.revision) || (a.revision as number) < 1
    || !POSTER_SIZES.includes(a.poster as PosterSize) || typeof a.summary !== 'boolean' || !TITLE_LINKS.includes(a.title_link as TitleLink)
    || typeof a.queued !== 'number' || !Array.isArray(a.triggers) || !Array.isArray(a.conditions)) return invalid()
  const code = isText(a.last_delivery_code) ? a.last_delivery_code : null
  const conditions = a.conditions.map((c) => (isObject(c) && isText(c.field) && OPERATORS.includes(c.operator as ConditionOperator) && isText(c.value)
    ? { field: c.field, operator: c.operator as ConditionOperator, value: c.value, label: isText(c.label) ? c.label : null } : invalid()))
  return {
    id: a.id as number,
    type: 'discord',
    name: a.name,
    enabled: a.enabled,
    matchAll: a.match_all,
    allServers: a.all_servers !== false,
    serviceTypes: Array.isArray(a.service_types) ? (a.service_types.every(isText) ? a.service_types as string[] : invalid()) : [],
    servers: a.servers === undefined || a.servers === null ? [] : serverIds(a.servers),
    hasWebhook: a.has_webhook,
    username: isText(a.username) ? a.username : '',
    avatarUrl: isText(a.avatar_url) ? a.avatar_url : '',
    colour: a.colour as number,
    poster: a.poster as PosterSize,
    summary: a.summary,
    titleLink: a.title_link as TitleLink,
    revision: a.revision as number,
    lastDeliveryAt: isText(a.last_delivery_at) ? a.last_delivery_at : null,
    lastDelivery: code ? { code, text: DELIVERY_TEXT[code] ?? 'Unknown result', ok: code === 'SENT' } : null,
    queued: Math.max(0, Math.trunc(a.queued)),
    triggers: parseTexts(a.triggers, known),
    savedTexts: Array.isArray(a.saved_texts) ? parseTexts(a.saved_texts, known) : [],
    conditions,
  }
}

export function parseDestinationSettings(value: unknown): DestinationSettings {
  if (!isObject(value) || !Array.isArray(value.destinations) || !Array.isArray(value.triggers) || !Array.isArray(value.parameters) || !Array.isArray(value.condition_fields)) return invalid()
  const triggers = value.triggers.map(parseTrigger)
  const known = new Set(triggers.map((t) => t.id))
  return {
    destinations: value.destinations.map((destination) => parseDestination(destination, known)),
    triggers,
    parameters: value.parameters.map(parseParameter),
    servers: Array.isArray(value.servers) ? value.servers.map(parseServer) : [],
    conditionFields: value.condition_fields.map(parseField),
  }
}

export async function fetchDestinationSettings(path: string): Promise<DestinationSettings> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDestinationSettings(data)
}

// A Discord channel webhook address, as Discord shows it under the channel's
// Integrations → Webhooks.
const WEBHOOK = /^https:\/\/((canary|ptb)\.)?discord(app)?\.com\/api(\/v[0-9]{1,2})?\/webhooks\/[0-9]{15,25}\/[A-Za-z0-9_-]{30,100}\/?$/

export const validWebhook = (url: string) => WEBHOOK.test(url.trim())

export const colourText = (colour: number) => `#${colour.toString(16).padStart(6, '0').toUpperCase()}`
const COLOUR = /^#[0-9A-Fa-f]{6}$/
export const DEFAULT_COLOUR = 0x3b82f6

/** The editor's form. Every trigger has text, prefilled with its default. */
export type DestinationDraft = InfoCard & {
  name: string
  enabled: boolean
  matchAll: boolean
  allServers: boolean
  serviceTypes: string[] // whole types, used when allServers is off
  servers: number[] // single servers, used when allServers is off
  webhookUrl: string // empty keeps the saved webhook
  username: string
  avatarUrl: string
  colour: string // #RRGGBB
  triggers: string[]
  text: Record<string, { title: string; message: string }>
  conditions: DestinationCondition[]
}

function defaultText(triggers: NotificationTrigger[]) {
  return Object.fromEntries(triggers.map((t) => [t.id, { title: t.defaultTitle, message: t.defaultMessage }]))
}

export const newDestinationDraft = (triggers: NotificationTrigger[]): DestinationDraft => ({
  name: 'Discord', enabled: true, matchAll: true, allServers: true, serviceTypes: [], servers: [], webhookUrl: '', username: '', avatarUrl: '', colour: colourText(DEFAULT_COLOUR),
  poster: 'large', summary: true, titleLink: 'info',
  triggers: [], text: defaultText(triggers), conditions: [],
})

/** The form as saved, with an empty webhook field. */
export function destinationDraft(destination: Destination, triggers: NotificationTrigger[]): DestinationDraft {
  const text = defaultText(triggers)
  for (const t of [...destination.triggers, ...destination.savedTexts]) {
    if (!text[t.trigger]) continue
    text[t.trigger] = { title: t.title ?? text[t.trigger].title, message: t.message ?? text[t.trigger].message }
  }
  return {
    name: destination.name, enabled: destination.enabled, matchAll: destination.matchAll, allServers: destination.allServers, serviceTypes: [...destination.serviceTypes], servers: [...destination.servers], webhookUrl: '', username: destination.username, avatarUrl: destination.avatarUrl,
    colour: colourText(destination.colour), poster: destination.poster, summary: destination.summary, titleLink: destination.titleLink,
    triggers: destination.triggers.map((t) => t.trigger), text, conditions: destination.conditions.map((c) => ({ ...c })),
  }
}

/** A new destination's form, prefilled from a saved one and named "Copy of …". */
export function duplicateDraft(destination: Destination, triggers: NotificationTrigger[]): DestinationDraft {
  return { ...destinationDraft(destination, triggers), name: `Copy of ${destination.name}`.slice(0, 80) }
}

const cardPayload = (card: InfoCard) => ({ poster: card.poster, summary: card.summary, title_link: card.titleLink })

/** A trigger's text as the server takes it: null where it's the default. */
export function triggerText(draft: DestinationDraft, trigger: NotificationTrigger): DestinationTrigger {
  const text = draft.text[trigger.id] ?? { title: trigger.defaultTitle, message: trigger.defaultMessage }
  return { trigger: trigger.id, title: text.title === trigger.defaultTitle ? null : text.title, message: text.message === trigger.defaultMessage ? null : text.message }
}

/** What would be saved: trimmed, triggers in settings order, default text as null. */
export function destinationPayload(draft: DestinationDraft, triggers: NotificationTrigger[]) {
  return {
    type: 'discord' as const,
    name: draft.name.trim(),
    enabled: draft.enabled,
    match_all: draft.matchAll,
    all_servers: draft.allServers,
    service_types: draft.allServers ? [] : [...new Set(draft.serviceTypes)].sort(),
    servers: draft.allServers ? [] : [...new Set(draft.servers)].sort((a, b) => a - b),
    webhook_url: draft.webhookUrl.trim(),
    username: draft.username.trim(),
    avatar_url: draft.avatarUrl.trim(),
    colour: COLOUR.test(draft.colour.trim()) ? Number.parseInt(draft.colour.trim().slice(1), 16) : -1,
    ...cardPayload(draft),
    triggers: triggers.filter((t) => draft.triggers.includes(t.id)).map((t) => triggerText(draft, t)),
    saved_texts: triggers.filter((t) => !draft.triggers.includes(t.id)).map((t) => triggerText(draft, t)).filter((t) => t.title !== null || t.message !== null),
    conditions: draft.conditions.map(({ field, operator, value }) => ({ field, operator, value: value.trim() })),
  }
}

/** Whether the form differs from what was saved, as the server would see it. */
export const draftChanged = (draft: DestinationDraft, saved: DestinationDraft, triggers: NotificationTrigger[]) =>
  JSON.stringify(destinationPayload(draft, triggers)) !== JSON.stringify(destinationPayload(saved, triggers))

const PARAMETER = /\{([a-z_]+)\}/g

/** The {parameters} in text that the trigger doesn't have. */
export function unknownParameters(text: string, trigger: NotificationTrigger): string[] {
  const out: string[] = []
  for (const [, name] of text.matchAll(PARAMETER)) {
    if (!trigger.parameters.includes(name) && !out.includes(name)) out.push(name)
  }
  return out
}

/** The trigger's parameters whose name or description has every word searched for, by category. */
export function parameterGroups(parameters: NotificationParameter[], trigger: NotificationTrigger, search: string): { group: string; parameters: NotificationParameter[] }[] {
  const words = search.toLowerCase().split(/\s+/).filter(Boolean)
  const found = parameters.filter((p) => {
    const text = `{${p.name}} ${p.description} ${p.note}`.toLowerCase()
    return trigger.parameters.includes(p.name) && words.every((word) => text.includes(word))
  })
  return [...new Set(found.map((p) => p.group))].map((group) => ({ group, parameters: found.filter((p) => p.group === group) }))
}

/** Text with a parameter put in place of the selection, or at the end, and where the cursor goes after it. */
export function insertParameter(text: string, name: string, start = text.length, end = start): { text: string; caret: number } {
  const token = `{${name}}`
  return { text: text.slice(0, start) + token + text.slice(end), caret: start + token.length }
}

export type DraftProblems = {
  name?: string
  webhook?: string
  username?: string
  avatar?: string
  colour?: string
  triggers?: string
  servers?: string
  conditions?: string
  text: Record<string, string>
}

/** What stops the form being saved, by section. */
export function draftProblems(draft: DestinationDraft, triggers: NotificationTrigger[], fields: ConditionField[], hasWebhook: boolean): DraftProblems {
  const problems: DraftProblems = { text: {} }
  const name = draft.name.trim(), webhook = draft.webhookUrl.trim(), username = draft.username.trim(), avatar = draft.avatarUrl.trim()
  if (!name || name.length > 80) problems.name = 'Give the destination a name of at most 80 characters.'
  if (webhook && !validWebhook(webhook)) problems.webhook = 'This isn’t a Discord webhook URL.'
  else if (draft.enabled && !webhook && !hasWebhook) problems.webhook = 'Add a webhook URL to turn this destination on.'
  if (username.length > 80 || /discord|clyde/i.test(username) || /[@#:`]/.test(username)) problems.username = 'Use at most 80 characters, without “discord”, “clyde”, @, #, : or `.'
  if (avatar && (!/^https:\/\/[^\s/@]+/.test(avatar) || avatar.length > 2048)) problems.avatar = 'Use an https:// address.'
  if (!draft.allServers && draft.servers.length === 0 && draft.serviceTypes.length === 0) problems.servers = 'Choose a server type or server, or All servers.'
  if (!COLOUR.test(draft.colour.trim())) problems.colour = 'Use a colour such as #3B82F6.'
  if (draft.conditions.length > 20 || draft.conditions.some((c) => {
    const field = fields.find((f) => f.id === c.field)
    const value = c.value.trim()
    return !field || !value || value.length > 256 || (c.operator === 'contains' && !field.text) || (field.options && !field.options.some((o) => o.value === value))
  })) problems.conditions = 'Finish or remove the incomplete conditions.'
  // Text for triggers that are off is saved too, so it is checked as well.
  for (const trigger of triggers) {
    const { id } = trigger
    const text = draft.text[id]
    if (!text) continue
    const bad = [...unknownParameters(text.title, trigger), ...unknownParameters(text.message, trigger)]
    if (bad.length) problems.text[id] = `${bad.map((name) => `{${name}}`).join(', ')} isn’t a parameter for ${trigger.label}.`
    else if (text.title.length > 256) problems.text[id] = 'The title is longer than 256 characters.'
    else if (text.message.length > 4096) problems.text[id] = 'The message is longer than 4,096 characters.'
  }
  return problems
}

export const hasProblems = (p: DraftProblems) =>
  Boolean(p.name || p.webhook || p.username || p.avatar || p.colour || p.triggers || p.servers || p.conditions || Object.keys(p.text).length)

/**
 * Adds an destination and returns its ID. With a blank webhook field, webhookFrom
 * names the destination whose saved webhook the new one uses.
 */
export async function createDestination(draft: DestinationDraft, triggers: NotificationTrigger[], webhookFrom: number | null = null): Promise<number> {
  const payload = destinationPayload(draft, triggers)
  const body = webhookFrom && !payload.webhook_url ? { ...payload, webhook_from: webhookFrom } : payload
  const { data } = await requestJson<{ data: { id: number } }>(DESTINATIONS_PATH, { method: 'POST', retryAuthentication: false, body: JSON.stringify(body) })
  return data.id
}

/** Replaces a saved destination. A blank webhook field keeps the saved webhook. */
export async function saveDestination(id: number, revision: number, draft: DestinationDraft, triggers: NotificationTrigger[]): Promise<void> {
  await requestJson(`${DESTINATIONS_PATH}/${id}`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision, ...destinationPayload(draft, triggers) }) })
}

export async function setDestinationEnabled(destination: Destination, enabled: boolean): Promise<void> {
  await requestJson(`${DESTINATIONS_PATH}/${destination.id}/enabled`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision: destination.revision, enabled }) })
}

export async function deleteDestination(destination: Destination): Promise<void> {
  await requestJson(`${DESTINATIONS_PATH}/${destination.id}?revision=${destination.revision}`, { method: 'DELETE', retryAuthentication: false })
}

// One trigger's text and the form's look, for a preview or a test.
function sampleMessage(draft: DestinationDraft, trigger: NotificationTrigger) {
  const payload = destinationPayload(draft, [trigger])
  return {
    webhook_url: payload.webhook_url, username: payload.username, avatar_url: payload.avatar_url, colour: payload.colour, ...cardPayload(draft),
    ...triggerText(draft, trigger),
  }
}

/**
 * Sends one sample message for a trigger with the form's look and text, to
 * the webhook in the form or, when that's blank, the saved destination's.
 */
export async function testDestination(draft: DestinationDraft, trigger: NotificationTrigger, destinationId: number | null): Promise<void> {
  await requestJson(`${DESTINATIONS_PATH}/test`, {
    method: 'POST',
    retryAuthentication: false,
    body: JSON.stringify({ ...(destinationId ? { destination_id: destinationId } : {}), ...sampleMessage(draft, trigger) }),
  })
}

/** The message a test would post: who posts it and its one embed. */
export type DiscordPreview = {
  username: string | null
  avatarUrl: string | null
  title: string
  description: string
  colour: number
  timestamp: string
  url: string | null // where the title links
  thumbnail: string | null // a small picture beside the text
  image: string | null // a large picture under it
  fields: { name: string; value: string }[]
}

// An optional https address in the message: null when absent.
function httpsAddress(value: unknown): string | null {
  if (value === undefined) return null
  if (typeof value !== 'string' || !/^https:\/\/[^\s/]+/.test(value)) throw Error('Invalid message preview')
  return value
}
const pictureAddress = (value: unknown) => httpsAddress(value === undefined ? undefined : (value as { url?: unknown } | null)?.url ?? null)

export function parseDiscordPreview(value: unknown): DiscordPreview {
  const m = value as { username?: unknown; avatar_url?: unknown; embeds?: unknown } | null
  const embed = Array.isArray(m?.embeds) && m.embeds.length === 1 ? m.embeds[0] as Record<string, unknown> : null
  if (!m || !embed || (m.username !== undefined && typeof m.username !== 'string') || (m.avatar_url !== undefined && typeof m.avatar_url !== 'string')
    || typeof embed.title !== 'string' || typeof embed.description !== 'string' || typeof embed.timestamp !== 'string' || Number.isNaN(Date.parse(embed.timestamp))
    || typeof embed.color !== 'number' || !Number.isInteger(embed.color) || embed.color < 0 || embed.color > 0xffffff) {
    throw Error('Invalid message preview')
  }
  const fields = embed.fields === undefined ? [] : embed.fields
  if (!Array.isArray(fields) || !fields.every((f) => isObject(f) && isText(f.name) && isText(f.value))) throw Error('Invalid message preview')
  return { username: (m.username as string | undefined) ?? null, avatarUrl: (m.avatar_url as string | undefined) ?? null,
    title: embed.title, description: embed.description, colour: embed.color, timestamp: embed.timestamp,
    url: httpsAddress(embed.url), thumbnail: pictureAddress(embed.thumbnail), image: pictureAddress(embed.image), fields: fields.map((f) => ({ name: f.name, value: f.value })) }
}

/** The message a test would post for the trigger, built by the server but not sent. The webhook stays out of it. With parameters, their names show in place of the sample details. */
export async function previewDestination(draft: DestinationDraft, trigger: NotificationTrigger, { showParameters = false, signal }: { showParameters?: boolean; signal?: AbortSignal } = {}): Promise<DiscordPreview> {
  const { data } = await requestJson<{ data: unknown }>(`${DESTINATIONS_PATH}/preview`, {
    method: 'POST',
    retryAuthentication: false,
    signal,
    body: JSON.stringify({ ...sampleMessage(draft, trigger), webhook_url: '', ...(showParameters ? { show_parameters: true } : {}) }),
  })
  return parseDiscordPreview(data)
}

export { discordMarkdown, type DiscordSegment } from './discordMarkdown'

/** A short list of an destination's triggers for its row, e.g. "Playback ×4 · Requests ×5". */
export function triggerSummary(destination: Destination, triggers: NotificationTrigger[]): string {
  const groups = new Map<string, number>()
  for (const t of triggers) {
    if (destination.triggers.some((a) => a.trigger === t.id)) groups.set(t.group, (groups.get(t.group) ?? 0) + 1)
  }
  if (groups.size === 0) return 'No triggers'
  return [...groups].map(([group, count]) => (count === 1 ? triggers.find((t) => t.group === group && destination.triggers.some((a) => a.trigger === t.id))!.label : `${group} ×${count}`)).join(' · ')
}
