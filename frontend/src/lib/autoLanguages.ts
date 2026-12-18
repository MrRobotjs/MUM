import { requestJson } from '../util/apiClient'

/** What Auto Languages does on one Plex server. */
export type AutoLanguageSettings = {
  enabled: boolean
  /** Which episodes follow a choice: the whole show or only its season. */
  update_level: 'show' | 'season'
  /** Only the episodes after the one played, or every other episode. */
  update_strategy: 'next' | 'all'
  on_play: boolean
  on_new_episodes: boolean
  nightly: boolean
  /** HH:MM in the server's local time. */
  nightly_time: string
  /** Shows with this label are left alone. */
  skip_label: string
}

export type AutoLanguageTrigger = 'play' | 'new_episode' | 'nightly'

export type AutoLanguageChange = {
  occurred_at: string
  trigger: AutoLanguageTrigger
  show: string
  user: string
  audio: string
  subtitles: string
  updated: number
}

export type AutoLanguageState = 'idle' | 'running' | 'recovering'

export type AutoLanguages = AutoLanguageSettings & {
  server_id: number
  server_name: string
  /** 0 until the settings are first saved; the values are then the defaults. */
  revision: number
  state: AutoLanguageState
  next_run_at: string | null
  last_started_at: string | null
  last_finished_at: string | null
  last_code: '' | 'finished' | 'failed'
  /** Newest first; left out of the Jobs list. */
  changes: AutoLanguageChange[]
}

export const AUTO_LANGUAGE_TRIGGERS: Record<AutoLanguageTrigger, string> = {
  play: 'Played',
  new_episode: 'New episode',
  nightly: 'Nightly check',
}

const isText = (v: unknown): v is string => typeof v === 'string'
const isTimestamp = (v: unknown): v is string | null => v === null || isText(v)
const CLOCK = /^([01]\d|2[0-3]):[0-5]\d$/

function parseChange(v: unknown): AutoLanguageChange | null {
  const c = v as AutoLanguageChange
  if (!c || !isText(c.occurred_at) || !(c.trigger in AUTO_LANGUAGE_TRIGGERS) || !isText(c.show) || !isText(c.user) || !isText(c.audio) || !isText(c.subtitles)
    || !Number.isSafeInteger(c.updated) || c.updated < 0) return null
  return { occurred_at: c.occurred_at, trigger: c.trigger, show: c.show, user: c.user, audio: c.audio, subtitles: c.subtitles, updated: c.updated }
}

/** Reads a server's Auto Languages from the API, or null when it isn't valid. */
export function parseAutoLanguages(v: unknown): AutoLanguages | null {
  const s = v as AutoLanguages & { changes?: unknown }
  if (!s || !Number.isSafeInteger(s.server_id) || s.server_id < 1 || !isText(s.server_name) || !Number.isSafeInteger(s.revision) || s.revision < 0
    || typeof s.enabled !== 'boolean' || !['show', 'season'].includes(s.update_level) || !['next', 'all'].includes(s.update_strategy)
    || typeof s.on_play !== 'boolean' || typeof s.on_new_episodes !== 'boolean' || typeof s.nightly !== 'boolean' || !isText(s.nightly_time) || !isText(s.skip_label)
    || !['idle', 'running', 'recovering'].includes(s.state) || !isTimestamp(s.next_run_at) || !isTimestamp(s.last_started_at) || !isTimestamp(s.last_finished_at)
    || !['', 'finished', 'failed'].includes(s.last_code)) return null
  const changes = Array.isArray(s.changes) ? s.changes.map(parseChange) : []
  if (changes.some((c) => c === null) || (s.changes !== undefined && !Array.isArray(s.changes))) return null
  return { ...autoLanguageValues(s), server_id: s.server_id, server_name: s.server_name, revision: s.revision, state: s.state, next_run_at: s.next_run_at,
    last_started_at: s.last_started_at, last_finished_at: s.last_finished_at, last_code: s.last_code, changes: changes as AutoLanguageChange[] }
}

/** The settings part, for the form. */
export const autoLanguageValues = (s: AutoLanguageSettings): AutoLanguageSettings => ({
  enabled: s.enabled, update_level: s.update_level, update_strategy: s.update_strategy, on_play: s.on_play,
  on_new_episodes: s.on_new_episodes, nightly: s.nightly, nightly_time: s.nightly_time, skip_label: s.skip_label,
})

export const autoLanguagesChanged = (saved: AutoLanguageSettings, values: AutoLanguageSettings) =>
  (Object.keys(autoLanguageValues(saved)) as (keyof AutoLanguageSettings)[]).some((key) => saved[key] !== values[key])

/** Why the form can't be saved, or null. */
export function autoLanguagesProblem(values: AutoLanguageSettings): string | null {
  if (!CLOCK.test(values.nightly_time)) return 'Pick a time for the nightly check.'
  if (values.skip_label !== values.skip_label.trim() || /[\r\n\t]/.test(values.skip_label)) return 'Leave spaces off the start and end of the label.'
  if ([...values.skip_label].length > 100) return 'Use a label of up to 100 characters.'
  return null
}

/** Where the nightly check stands, for the Jobs page. */
export function autoLanguageJobState(s: AutoLanguages): 'off' | 'running' | 'recovering' | 'scheduled' | 'paused' {
  if (s.state !== 'idle') return s.state
  if (!s.enabled) return 'off'
  return s.next_run_at ? 'scheduled' : 'paused'
}

export async function fetchAutoLanguages(server: number): Promise<AutoLanguages> {
  const { data } = await requestJson<{ data: unknown }>(`/api/servers/${server}/auto-languages`, { retryAuthentication: false })
  const parsed = parseAutoLanguages(data)
  if (!parsed) throw new Error('Auto Languages unavailable')
  return parsed
}

export async function fetchAutoLanguagesList(): Promise<AutoLanguages[]> {
  const { data } = await requestJson<{ data: { servers?: unknown } }>('/api/settings/auto-languages', { retryAuthentication: false })
  const list = Array.isArray(data?.servers) ? data.servers.map(parseAutoLanguages) : null
  if (!list || list.some((s) => s === null)) throw new Error('Auto Languages unavailable')
  return list as AutoLanguages[]
}

export async function saveAutoLanguages(saved: AutoLanguages, values: AutoLanguageSettings): Promise<void> {
  await requestJson(`/api/servers/${saved.server_id}/auto-languages`, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision: saved.revision, ...autoLanguageValues(values) }) })
}

export async function runAutoLanguagesNow(server: number): Promise<void> {
  await requestJson(`/api/servers/${server}/auto-languages/run`, { method: 'POST', retryAuthentication: false, body: '{}' })
}
