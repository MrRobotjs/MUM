import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseTMDBSettings } from '../lib/tmdbSettings'

/** Which TMDB key Discover uses, for Settings → Integrations. */
export const useTMDBSettings = () => {
  const { data, error, isLoading, mutate } = useSWR('/api/settings/tmdb', async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseTMDBSettings(data)
  })
  return { settings: data, loading: isLoading, error, refresh: mutate }
}
