import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseOverview } from '../lib/arrAppsOverview'

/** The Arr Apps overview: every app's Keep searching at a glance. */
export const useArrAppsOverview = () => {
  const { data, error, isLoading, mutate } = useSWR('/api/arr-apps/overview', async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseOverview(data)
  }, { refreshInterval: 15000 })
  return { overview: data, loading: isLoading, error, refresh: mutate }
}
