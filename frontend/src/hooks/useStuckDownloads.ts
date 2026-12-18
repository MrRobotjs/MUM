import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseStuckDownloadsList, type StuckDownloads } from '../lib/stuckDownloads'

const empty: StuckDownloads[] = []

/**
 * Stuck downloads settings, current strikes and recent removals for every
 * Radarr and Sonarr server. Off (enabled false) reads nothing.
 */
export const useStuckDownloads = (enabled = true) => {
  const { data, error, isLoading, mutate } = useSWR(enabled ? '/api/arr-servers/stuck-downloads' : null, async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseStuckDownloadsList(data)
  }, { refreshInterval: 15000 })
  return { stuck: data ?? empty, loading: isLoading, error, refresh: mutate }
}
