import useSWR from 'swr'
import { fetchPlanMembers, planMembersPath, type PlanMember } from '../lib/planMembers'

/** Access is being changed, or will be as soon as MUM gets to it. */
const moving = (m: PlanMember) => m.working || (m.status === 'ended' && !m.held && m.servers.some((s) => s.state !== 'ended' && s.state !== 'attention'))

/** Everyone on a plan, or one person's membership. Read again every moment while access is being changed. */
export const usePlanMembers = (user?: string, on = true) =>
  useSWR<PlanMember[]>(on ? planMembersPath(user) : null, fetchPlanMembers, { refreshInterval: (members) => (members?.some(moving) ? 1500 : 0) })
