import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseArrServers, type ArrServer } from '../lib/arrServers'

const emptyServers: ArrServer[] = []

/** Every Radarr and Sonarr server, for Settings → Integrations. */
export const useArrServers = () => {
  const { data, error, isLoading, mutate } = useSWR('/api/arr-servers', async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseArrServers(data)
  })
  return { servers: data ?? emptyServers, loading: isLoading, error, refresh: mutate }
}
