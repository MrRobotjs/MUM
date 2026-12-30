import { includedLibrary, type PlanLibrary } from './includedLibraries'
import { parsePlanOffer, type PlanOffer } from './ownSubscription'
import type { PlanPrice } from './plans'

/** A plan of an invite, as someone opening it sees it. */
export type InvitedPlan = PlanOffer & {
  /** They pay before anything is set up. */
  pay_first: boolean
  /** Every place is taken. */
  full: boolean
  includedLibraries: PlanLibrary[]
}

const FIELDS = ['id', 'revision', 'name', 'description', 'price', 'year_amount', 'length_days', 'trial_days', 'servers', 'request_permissions', 'request_limits', 'pay_first', 'full', 'included_libraries'] as const

/** A plan as it was sent, with nothing but what is known about it. */
export type InvitedPlanData = Record<typeof FIELDS[number], unknown>

export function invitedPlan(value: unknown): InvitedPlan {
  const p = value as InvitedPlan & { included_libraries?: PlanLibrary[] }
  const offer = parsePlanOffer(value)
  if (typeof p.pay_first !== 'boolean' || typeof p.full !== 'boolean') throw Error('Invalid plan')
  const libraries = p.included_libraries ?? []
  if (!Array.isArray(libraries)) throw Error('Invalid plan libraries')
  const includedLibraries = libraries.map(l => {
    if (!l || !offer.servers.some(s => s.id === l.server_id)) throw Error('Invalid plan library server')
    return { server_id: l.server_id, ...includedLibrary(l) }
  })
  return { ...offer, includedLibraries, pay_first: p.pay_first, full: p.full }
}

/** The plans of an invite, checked. An invite that gives servers has none. */
export function invitedPlansData(value: unknown): InvitedPlanData[] {
  if (value === null || value === undefined) return []
  if (!Array.isArray(value) || value.length > 20) throw Error('Invalid plans')
  return value.map((p: InvitedPlanData) => {
    invitedPlan(p)
    return Object.fromEntries(FIELDS.map((name) => [name, p[name]])) as InvitedPlanData
  })
}

export const isPeriod = (value: unknown): value is PlanPrice['every'] => value === 'month' || value === 'year'
