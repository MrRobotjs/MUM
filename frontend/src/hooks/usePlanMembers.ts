import useSWR from 'swr'
import { awaitingAcceptance, fetchPlanMembers, fetchUserSubscription, PLAN_MEMBERS_PATH, planMembersPath, type PlanMember, type UserSubscription } from '../lib/planMembers'

/** Access is being changed, or will be as soon as MUM gets to it. */
const moving = (m: PlanMember) => m.working || (m.status === 'ended' && !m.held && m.servers.some((s) => s.state !== 'ended' && s.state !== 'attention'))

// Changes in progress settle quickly. Pending invitations are checked on the
// server every 30 seconds and can stay open for days.
function memberRefreshInterval(members: PlanMember[] = []) {
  if (members.some(moving)) return 1500
  return members.some(member => member.servers.some(server => awaitingAcceptance(member, server))) ? 30000 : 0
}

export const usePlanMembers = () =>
  useSWR<PlanMember[]>(PLAN_MEMBERS_PATH, fetchPlanMembers, { refreshInterval: memberRefreshInterval })

/** One person's plan and whether they see subscriptions. */
export const useUserSubscription = (user: string, on: boolean) =>
  useSWR<UserSubscription>(on ? planMembersPath(user) : null, () => fetchUserSubscription(user), { refreshInterval: (data) => data?.member ? memberRefreshInterval([data.member]) : 0 })
