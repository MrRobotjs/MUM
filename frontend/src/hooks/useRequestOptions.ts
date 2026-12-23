import useSWR from 'swr'
import { fetchRequestOptions, requestOptionsPath, type RequestMediaType } from '../lib/requests'

/** The Arr apps a Request Advanced holder can send this kind of request to; asks only while enabled. */
export const useRequestOptions = (kind: RequestMediaType, fourK: boolean, enabled: boolean) =>
  useSWR(enabled ? requestOptionsPath(kind, fourK) : null, fetchRequestOptions, { revalidateOnFocus: false, shouldRetryOnError: false })
