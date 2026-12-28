import { useMemo } from 'react'
import useSWR from 'swr'
import { useAuth } from '../contexts/AuthContext'
import { fetchPlans, PLANS_PATH, type PlanServerInfo } from '../lib/plans'
import { fetchShareableServers, SHAREABLE_SERVERS_PATH } from '../lib/shareableServers'

/** Whether Subscriptions is turned on in Settings. */
export const useSubscriptionsFeature = () => useAuth().session?.feature_flags?.subscriptions === true

/** Every plan, archived ones last, and the currencies a plan can be priced in. */
export const usePlans = (on = true) => useSWR(on ? PLANS_PATH : null, fetchPlans)

const NO_SERVERS: PlanServerInfo[] = []

/** The media servers and their libraries, for choosing what a plan gives. */
export function usePlanServers() {
  const { data, error } = useSWR(SHAREABLE_SERVERS_PATH, fetchShareableServers)
  const libraries = useMemo(() => new Map((data ?? []).map((s) => [s.id, s.libraries.map((l) => ({ id: l.external_id, name: l.name }))])), [data])
  return { servers: data ?? NO_SERVERS, libraries, loading: !data, error: error as Error | undefined }
}
