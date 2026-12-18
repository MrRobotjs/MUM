import useSWR from 'swr'
import { ALLOWANCE_PATH, fetchAllowance } from '../lib/requestLimits'
import { readRequestData, useRequestCacheKey } from './useRequests'

/** What the signed-in person may still request; refreshed with the request lists. */
export const useRequestAllowance = (enabled = true) => {
  const key = useRequestCacheKey()
  return useSWR(key(enabled ? ALLOWANCE_PATH : null), readRequestData(fetchAllowance)).data
}
