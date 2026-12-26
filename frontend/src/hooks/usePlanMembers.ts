import useSWR from 'swr'
import { fetchPlanMembers, fetchUserSubscription, PLAN_MEMBERS_PATH, planMembersPath, type PlanMember, type UserSubscription } from '../lib/planMembers'

/** Access is being changed, or will be as soon as MUM gets to it. */
const moving = (m: PlanMember) => m.working || (m.status === 'ended' && !m.held && m.servers.some((s) => s.state !== 'ended' && s.state !== 'attention'))

/** Everyone on a plan. Read again every moment while access is being changed. */
export const usePlanMembers = () =>
  useSWR<PlanMember[]>(PLAN_MEMBERS_PATH, fetchPlanMembers, { refreshInterval: (members) => (members?.some(moving) ? 1500 : 0) })

/** One person's plan and whether they see subscriptions. */
export const useUserSubscription = (user: string, on: boolean) =>
  useSWR<UserSubscription>(on ? planMembersPath(user) : null, () => fetchUserSubscription(user), { refreshInterval: (data) => (data?.member && moving(data.member) ? 1500 : 0) })
