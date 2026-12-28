import { requestJson } from '../util/apiClient'
import type { Plan } from './plans'

export type InvitationOptions = {
  /** Which Discord requirements an invite can have, and the ones new invites start with. */
  discord: { invite_ready: boolean; membership_ready: boolean; default_require_discord_auth: boolean; default_require_discord_guild_membership: boolean }
  /** The plans it can offer, or null while Subscriptions is off. */
  plans: Plan[] | null
  /** The plans people pay for before they join. */
  pay_first: number[]
}

export const INVITATION_OPTIONS_PATH = '/api/invitations/options'

export async function fetchInvitationOptions(): Promise<InvitationOptions> {
  const { data } = await requestJson<{ data: InvitationOptions }>(INVITATION_OPTIONS_PATH)
  if (!data?.discord || !Array.isArray(data.pay_first) || data.plans !== null && !Array.isArray(data.plans)) throw Error('Invalid invitation options')
  return data
}
