import useSWR from 'swr'
import { fetchInvitationOptions, INVITATION_OPTIONS_PATH } from '../lib/invitationOptions'

/** What a new or changed invite can offer besides servers. */
export const useInvitationOptions = (on: boolean) => useSWR(on ? INVITATION_OPTIONS_PATH : null, fetchInvitationOptions)
