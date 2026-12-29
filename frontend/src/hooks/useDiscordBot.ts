import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { DISCORD_BOT_PATH, type DiscordBot, type DiscordServerChannels } from '../lib/discordBot'

/** The Discord bot's settings and how it is doing. Off (enabled false) reads nothing. */
export const useDiscordBot = (enabled = true) => {
  const { data, error, mutate } = useSWR<{ data: DiscordBot }>(
    enabled ? DISCORD_BOT_PATH : null,
    (url: string) => requestJson<{ data: DiscordBot }>(url),
    { refreshInterval: (latest) => (latest?.data.state === 'connecting' ? 2000 : latest?.data.enabled ? 30_000 : 0) }
  )
  return { bot: data?.data ?? null, error, refresh: () => mutate(), update: (bot: DiscordBot) => mutate({ data: bot }, { revalidate: false }) }
}

/** The Discord servers the bot is in, with their channels. MUM asks Discord each time. */
export const useDiscordBotChannels = (enabled: boolean) => {
  const { data, error, isValidating, mutate } = useSWR<{ data: { discord_servers: DiscordServerChannels[] } }>(
    enabled ? `${DISCORD_BOT_PATH}/channels` : null,
    (url: string) => requestJson<{ data: { discord_servers: DiscordServerChannels[] } }>(url),
    { shouldRetryOnError: false }
  )
  return { discordServers: data?.data.discord_servers ?? null, error, checking: isValidating, check: () => mutate() }
}
