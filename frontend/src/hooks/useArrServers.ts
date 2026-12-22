import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseArrServers, type ArrServer } from '../lib/arrServers'

const emptyServers: ArrServer[] = []

/** Every Radarr and Sonarr app, for their settings, pages and the sidebar. Off (enabled false) reads nothing. */
export const useArrServers = (enabled = true) => {
  const { data, error, isLoading, mutate } = useSWR(enabled ? '/api/arr-servers' : null, async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseArrServers(data)
  })
  return { servers: data ?? emptyServers, loading: isLoading, error, refresh: mutate }
}
