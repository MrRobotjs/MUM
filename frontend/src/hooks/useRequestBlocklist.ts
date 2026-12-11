import useSWR from 'swr'
import { BLOCKLIST_PATH, fetchBlocklist } from '../lib/requestBlocklist'

/** The titles administrators blocked from requests, newest first. */
export const useRequestBlocklist = () => useSWR(BLOCKLIST_PATH, fetchBlocklist)
