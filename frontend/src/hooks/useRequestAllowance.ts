import useSWR from 'swr'
import { ALLOWANCE_PATH, fetchAllowance } from '../lib/requestLimits'

/** What the signed-in person may still request; refreshed with the request lists. */
export const useRequestAllowance = (enabled = true) => useSWR(enabled ? ALLOWANCE_PATH : null, fetchAllowance).data
