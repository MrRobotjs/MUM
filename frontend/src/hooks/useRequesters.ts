import { useEffect, useState } from 'react'
import useSWR from 'swr'
import { fetchRequesters, requestersPath, type RequestMediaType } from '../lib/requests'

/** People whose name matches search who could request this kind of title;
 * asks only while enabled, a moment after typing stops. */
export function useRequesters(kind: RequestMediaType, fourK: boolean, search: string, enabled: boolean) {
  const [settled, setSettled] = useState(search)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(search), 300)
    return () => clearTimeout(timer)
  }, [search])
  return useSWR(enabled ? requestersPath(kind, fourK, settled) : null, fetchRequesters, { keepPreviousData: true })
}
