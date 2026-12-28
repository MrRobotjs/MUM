import useSWR from 'swr'
import { requestJson } from '../util/apiClient'
import { parseTMDBSettings } from '../lib/tmdbSettings'

/** Which TMDB key Discover uses, for Settings → Integrations. Off (enabled false) reads nothing. */
export const useTMDBSettings = (enabled = true) => {
  const { data, error, isLoading, mutate } = useSWR(enabled ? '/api/settings/tmdb' : null, async (url: string) => {
    const { data } = await requestJson<{ data: unknown }>(url)
    return parseTMDBSettings(data)
  })
  return { settings: data, loading: isLoading, error, refresh: mutate }
}
