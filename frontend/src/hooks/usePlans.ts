import { useMemo } from 'react'
import useSWR from 'swr'
import { useAuth } from '../contexts/AuthContext'
import { fetchPlans, PLANS_PATH, type PlanServerInfo } from '../lib/plans'
import { requestJson } from '../util/apiClient'

/** Whether Subscriptions is turned on in Settings. */
export const useSubscriptionsFeature = () => useAuth().session?.feature_flags?.subscriptions === true

/** Every plan, archived ones last, and the currencies a plan can be priced in. */
export const usePlans = (on = true) => useSWR(on ? PLANS_PATH : null, fetchPlans)

type PlanLibrary = { server_id: number; external_id: string; name: string }
const NO_SERVERS: PlanServerInfo[] = []

/** The media servers and their libraries, for choosing what a plan gives. */
export function usePlanServers() {
  const servers = useSWR('/api/servers', (path: string) => requestJson<{ data: PlanServerInfo[] }>(path))
  const libraries = useSWR('/api/libraries', (path: string) => requestJson<{ data: PlanLibrary[] }>(path))
  const byServer = useMemo(() => {
    const map = new Map<number, { id: string; name: string }[]>()
    for (const l of libraries.data?.data ?? []) map.set(l.server_id, [...(map.get(l.server_id) ?? []), { id: l.external_id, name: l.name }])
    return map
  }, [libraries.data])
  return { servers: servers.data?.data ?? NO_SERVERS, libraries: byServer, loading: !servers.data || !libraries.data, error: (servers.error ?? libraries.error) as Error | undefined }
}
