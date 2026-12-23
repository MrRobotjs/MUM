import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseArrApps, type ArrApp } from '../lib/arrApps'

const emptyApps: ArrApp[] = []

/** Every Radarr and Sonarr app, for their settings, pages and the sidebar. Off (enabled false) reads nothing. */
export const useArrApps = (enabled = true) => {
  const { data, error, isLoading, mutate } = useSWR(enabled ? '/api/arr-apps' : null, async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseArrApps(data)
  })
  return { apps: data ?? emptyApps, loading: isLoading, error, refresh: mutate }
}
