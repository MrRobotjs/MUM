import { useEffect } from 'react'
import { fetchArrAppSummaries, useDashboardData } from '../lib/dashboard'
import { subscribeToChannel } from '../lib/realtimeSocket'

/** Each Arr app's Keep searching and Stuck downloads figures, for administrators. Off (enabled false) reads nothing. */
export const useArrAppSummaries = (enabled = true) => {
  const result = useDashboardData(enabled ? 'dashboard:arr-apps' : null, fetchArrAppSummaries, 30_000)
  const { mutate } = result
  useEffect(() => enabled ? subscribeToChannel('system.keep_searching', (event) => { if (event.type === 'KeepSearching') void mutate() }) : undefined, [enabled, mutate])
  return result
}
