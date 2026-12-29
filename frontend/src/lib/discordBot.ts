import { requestJson } from '../util/apiClient'

export const DISCORD_BOT_PATH = '/api/settings/discord-bot'

/** What the live message can show, in the order it is offered. */
export const LIVE_MESSAGE_STATISTICS = [
  { key: 'status', label: 'Online or offline' },
  { key: 'streams', label: 'Streams' },
  { key: 'transcoding', label: 'Transcoding' },
  { key: 'bandwidth', label: 'Bandwidth' },
  { key: 'library_totals', label: 'Library totals' },
  { key: 'downloads', label: 'Downloads from Arr apps' },
  { key: 'statistics', label: 'Statistics button' },
] as const
export type LiveMessageStatistic = typeof LIVE_MESSAGE_STATISTICS[number]['key']
type Shows = Record<LiveMessageStatistic, boolean>

/** A statistics channel is a name with a number, so it can't hold a list or a button. */
export type ChannelStatistic = Exclude<LiveMessageStatistic, 'downloads' | 'statistics'>
export const isChannelStatistic = (key: LiveMessageStatistic): key is ChannelStatistic => key !== 'downloads' && key !== 'statistics'
export type StatisticsLayout = 'one_category' | 'per_server'

export type DiscordBotLibrary = { id: number; name: string; library_type: string; chosen: boolean }
export type DiscordBotServer = { id: number; server_nickname: string; service_type: string; chosen: boolean; libraries: DiscordBotLibrary[] }
export type DiscordBot = {
  revision: number
  enabled: boolean
  token_set: boolean
  bot_name: string | null
  invite_url: string | null
  state: 'off' | 'connecting' | 'connected' | 'stopped'
  problem: string | null
  live_message: {
    enabled: boolean
    channel: { id: string; name: string; discord_server_id: string; discord_server_name: string } | null
    show_people: boolean
    shows: Shows
    updated_at: string | null
    problem: string | null
  }
  statistics_channels: {
    enabled: boolean
    discord_server: { id: string; name: string } | null
    layout: StatisticsLayout
    shows: Record<ChannelStatistic, boolean>
    servers: number[]
    libraries: number[]
    problem: string | null
  }
  requests: {
    enabled: boolean
    discord_server: { id: string; name: string } | null
    channel: { id: string; name: string } | null
    review_channel: { id: string; name: string } | null
    issues: boolean
    /** People can link their Discord account, which the commands need. */
    linking_ready: boolean
    problem: string | null
  }
  maintenance: { enabled: boolean; servers: number[]; reason: string; ends_at: string | null }
  servers: DiscordBotServer[]
}
export type DiscordServerChannels = { id: string; name: string; channels: { id: string; name: string }[] }

/** What the Bot tab edits. */
export type DiscordBotForm = {
  enabled: boolean
  live: boolean
  channelId: string
  showPeople: boolean
  shows: Shows
  servers: number[]
  libraries: number[]
  channels: { on: boolean; discordServerId: string; layout: StatisticsLayout; shows: Record<ChannelStatistic, boolean>; servers: number[]; libraries: number[] }
  /** Without a channel the commands answer anywhere; without a review channel helpers approve only in MUM. */
  requests: { on: boolean; discordServerId: string; channelId: string; reviewChannelId: string; issues: boolean }
  /** endsAt is what a date and time box holds, in the browser's time zone; empty for no end. */
  maintenance: { on: boolean; servers: number[]; reason: string; endsAt: string }
}

export const MAINTENANCE_REASON_LIMIT = 200

const localMinute = (at: string | null): string => {
  if (at === null) return ''
  const time = new Date(at)
  return new Date(time.getTime() - time.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}

export const discordBotForm = (bot: DiscordBot): DiscordBotForm => ({
  enabled: bot.enabled,
  live: bot.live_message.enabled,
  channelId: bot.live_message.channel?.id ?? '',
  showPeople: bot.live_message.show_people,
  shows: { ...bot.live_message.shows },
  servers: bot.servers.filter((server) => server.chosen).map((server) => server.id),
  libraries: bot.servers.flatMap((server) => server.libraries.filter((library) => library.chosen).map((library) => library.id)),
  channels: {
    on: bot.statistics_channels.enabled,
    discordServerId: bot.statistics_channels.discord_server?.id ?? '',
    layout: bot.statistics_channels.layout,
    shows: { ...bot.statistics_channels.shows },
    servers: bot.statistics_channels.servers,
    libraries: bot.statistics_channels.libraries,
  },
  requests: {
    on: bot.requests.enabled,
    discordServerId: bot.requests.discord_server?.id ?? '',
    channelId: bot.requests.channel?.id ?? '',
    reviewChannelId: bot.requests.review_channel?.id ?? '',
    issues: bot.requests.issues,
  },
  maintenance: { on: bot.maintenance.enabled, servers: bot.maintenance.servers, reason: bot.maintenance.reason, endsAt: localMinute(bot.maintenance.ends_at) },
})

const sorted = (ids: number[]) => [...ids].sort((a, b) => a - b)

/** The media servers that the live message or the statistics channels include. */
export const serversInDiscord = (form: DiscordBotForm): number[] =>
  [...new Set([...(form.live ? form.servers : []), ...(form.channels.on ? form.channels.servers : [])])]

/** Maintenance is on, but nothing in Discord would show it. */
export const maintenanceUnseen = ({ maintenance, live, servers, channels }: DiscordBotForm): boolean =>
  maintenance.on && !(live && maintenance.servers.some((id) => servers.includes(id))) &&
  !(channels.on && channels.shows.status && maintenance.servers.some((id) => channels.servers.includes(id))) && maintenance.servers.length > 0

/** What keeps maintenance from being saved. */
export const maintenanceMistake = ({ enabled, maintenance }: DiscordBotForm, now: number): string | null => {
  if (!enabled || !maintenance.on) return null
  if (maintenance.servers.length === 0) return 'Choose which media servers are under maintenance.'
  if (maintenance.endsAt !== '' && Date.parse(maintenance.endsAt) <= now) return 'The end of the maintenance has already passed. Choose a later one, or turn maintenance off.'
  return null
}

/** The save body. The IDs are sorted, so choosing something and taking it back leaves nothing to save. */
export const discordBotPayload = (form: DiscordBotForm, revision: number) => ({
  revision,
  enabled: form.enabled,
  live_message: { enabled: form.live, channel_id: form.channelId, show_people: form.showPeople, shows: form.shows },
  servers: sorted(form.servers),
  libraries: sorted(form.libraries),
  statistics_channels: { enabled: form.channels.on, discord_server_id: form.channels.discordServerId, layout: form.channels.layout, shows: form.channels.shows, servers: sorted(form.channels.servers), libraries: sorted(form.channels.libraries) },
  requests: { enabled: form.requests.on, discord_server_id: form.requests.discordServerId, channel_id: form.requests.channelId, review_channel_id: form.requests.reviewChannelId, issues: form.requests.issues },
  maintenance: { enabled: form.maintenance.on, servers: sorted(form.maintenance.servers), reason: form.maintenance.reason.trim(), ends_at: form.maintenance.on && form.maintenance.endsAt !== '' ? new Date(form.maintenance.endsAt).toISOString() : null },
})

export const discordBotChanged = (form: DiscordBotForm, bot: DiscordBot): boolean =>
  JSON.stringify(discordBotPayload(form, 0)) !== JSON.stringify(discordBotPayload(discordBotForm(bot), 0))

/** Chooses or drops one ID. */
export const withChoice = (ids: number[], id: number, chosen: boolean): number[] =>
  chosen ? [...new Set([...ids, id])] : ids.filter((other) => other !== id)

/** The Discord server someone most likely means: the live message's, or the only one the bot is in. */
export const likelyDiscordServer = (bot: DiscordBot, servers: DiscordServerChannels[] | null): string =>
  bot.live_message.channel?.discord_server_id ?? (servers?.length === 1 ? servers[0].id : '')

/** Why the bot stopped, and what to do about it. */
export const discordBotProblem = (problem: string | null): string | null => {
  switch (problem) {
    case null: return null
    case 'token_refused': return 'Discord doesn’t accept the token any more. Get a new one in the Developer Portal and change it here.'
    case 'key_lost': return 'The file discord.key is missing from MUM’s data folder, so the saved token can’t be read. Paste the token again.'
    default: return 'Discord refused the connection. Check the bot in the Developer Portal, then change its token here.'
  }
}

/** Why the live message isn't up to date. */
export const liveMessageProblem = (problem: string | null): string | null => {
  switch (problem) {
    case null: return null
    case 'token_refused': return discordBotProblem(problem)
    case 'no_access': return 'The bot may not post in this channel. In Discord, give it View Channel, Send Messages and Embed Links there.'
    case 'channel_gone': return 'The bot can’t find this channel. It may have been deleted, or the bot left the Discord server.'
    case 'unreachable': return 'Discord couldn’t be reached. MUM tries again every minute.'
    default: return 'Discord didn’t accept the message. MUM tries again every minute.'
  }
}

/** Why the statistics channels aren't up to date. */
export const statisticsChannelsProblem = (problem: string | null): string | null => {
  switch (problem) {
    case null: return null
    case 'token_refused': return discordBotProblem(problem)
    case 'no_access': return 'The bot may not make or change channels in this Discord server. Give it access, then wait a minute.'
    case 'unreachable': return 'Discord couldn’t be reached. MUM tries again every minute.'
    default: return 'Discord didn’t accept a channel. The Discord server may be full: it can hold 500 channels.'
  }
}

/** Why requests in Discord don't work. */
export const discordRequestsProblem = (problem: string | null): string | null => {
  switch (problem) {
    case null: return null
    case 'token_refused': return discordBotProblem(problem)
    case 'requests_off': return 'MUM takes no requests right now. Turn them on in Settings → Discover, and check that an Arr app takes requests.'
    case 'no_access': return 'The bot may not post where helpers approve. In Discord, give it View Channel, Send Messages and Embed Links there.'
    case 'channel_gone': return 'The bot can’t find the channel where helpers approve. Choose another one, or check that the bot is still in the Discord server.'
    case 'unreachable': return 'Discord couldn’t be reached. MUM tries again every minute.'
    default: return 'Discord didn’t accept a command or a message. MUM tries again every minute.'
  }
}

const LIBRARY_ICONS: Record<string, string> = {
  movie: '🎬', movies: '🎬', show: '📺', tvshows: '📺', series: '📺', artist: '🎵', music: '🎵', audiobook: '🎧', audiobooks: '🎧', podcast: '🎧',
  book: '📚', books: '📚', comic: '📚', comics: '📚', manga: '📚', ebook: '📚', game: '🎮', rom: '🎮', photo: '🖼️', photos: '🖼️',
}
const CATEGORY_CHANNELS = 50

export type StatisticsCategory = { key: string; name: string; channels: { key: string; name: string }[]; left: number }

/** The categories and channels a choice creates, with example numbers. left is how many don't fit. */
export const statisticsCategories = (form: DiscordBotForm, all: DiscordBotServer[]): StatisticsCategory[] => {
  const { layout, shows, servers, libraries } = form.channels
  const chosen = all.filter((server) => servers.includes(server.id))
  const category = (key: string, name: string, included: DiscordBotServer[]): StatisticsCategory => {
    const channels = [
      ...(shows.status ? included.map((server) => ({ key: `status-${server.id}`, name: `🟢 ${layout === 'one_category' ? server.server_nickname : 'Status'}: Online` })) : []),
      ...(shows.streams ? [{ key: 'streams', name: '▶️ Streams: 2' }] : []),
      ...(shows.transcoding ? [{ key: 'transcoding', name: '🔄 Transcoding: 1' }] : []),
      ...(shows.bandwidth ? [{ key: 'bandwidth', name: '📶 Bandwidth: 24 Mbps' }] : []),
      ...(shows.library_totals ? included.flatMap((server) => server.libraries.filter((library) => libraries.includes(library.id)).map((library) => ({ key: `library-${library.id}`, name: `${LIBRARY_ICONS[library.library_type.toLowerCase()] ?? '📁'} ${library.name}: 1,234` }))) : []),
    ]
    return { key, name, channels: channels.slice(0, CATEGORY_CHANNELS), left: Math.max(channels.length - CATEGORY_CHANNELS, 0) }
  }
  const categories = layout === 'one_category' ? (chosen.length > 0 ? [category('all', '📊 Media servers', chosen)] : []) : chosen.map((server) => category(String(server.id), `📊 ${server.server_nickname}`, [server]))
  return categories.filter((one) => one.channels.length > 0)
}

export const saveDiscordBot = async (form: DiscordBotForm, revision: number): Promise<DiscordBot> =>
  (await requestJson<{ data: DiscordBot }>(DISCORD_BOT_PATH, { method: 'PUT', body: JSON.stringify(discordBotPayload(form, revision)) })).data

export const saveDiscordBotToken = async (token: string, revision: number): Promise<DiscordBot> =>
  (await requestJson<{ data: DiscordBot }>(`${DISCORD_BOT_PATH}/token`, { method: 'PUT', body: JSON.stringify({ revision, token: token.trim() }) })).data
