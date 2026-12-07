import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseKeepSearchingList, type KeepSearching } from '../lib/keepSearching'

const empty: KeepSearching[] = []

/** Keep searching settings and recent runs for every Radarr and Sonarr server. */
export const useKeepSearching = () => {
  const { data, error, isLoading, mutate } = useSWR('/api/arr-servers/keep-searching', async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseKeepSearchingList(data)
  }, { refreshInterval: 15000 })
  return { searches: data ?? empty, loading: isLoading, error, refresh: mutate }
}
