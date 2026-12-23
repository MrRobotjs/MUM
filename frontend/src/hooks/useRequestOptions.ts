import useSWR from 'swr'
import type { DiscoverMediaType } from '../lib/discover'
import { fetchRequestOptions, requestOptionsPath } from '../lib/requests'

/** The Radarr or Sonarr apps a Request Advanced holder can send this kind of request to; asks only while enabled. */
export const useRequestOptions = (kind: DiscoverMediaType, fourK: boolean, enabled: boolean) =>
  useSWR(enabled ? requestOptionsPath(kind, fourK) : null, fetchRequestOptions, { revalidateOnFocus: false, shouldRetryOnError: false })
