import useSWR from 'swr'
import { fetchAdvancedRequests, advancedRequestsPath, type RequestMediaType } from '../lib/requests'

/** The Arr apps someone with Advanced Requests can send this kind of request to; asks only while enabled. */
export const useAdvancedRequests = (kind: RequestMediaType, fourK: boolean, enabled: boolean) =>
  useSWR(enabled ? advancedRequestsPath(kind, fourK) : null, fetchAdvancedRequests, { revalidateOnFocus: false, shouldRetryOnError: false })
