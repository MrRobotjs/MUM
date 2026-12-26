import { requestJson } from '../util/apiClient'
import { MEMBER_ACCESS_CODES, MEMBER_SERVER_STATES, MEMBER_STATUSES, thenPlan, type MemberAccessCode, type MemberServerState, type MemberStatus } from './planMembers'
import { parsePlanValues, parsePrice, type PlanPrice, type PlanServerInfo, type PlanValues } from './plans'

/** A plan the way members see it: its servers and libraries by name. */
export type PlanOffer = { id: number; revision: number; values: PlanValues; servers: (PlanServerInfo & { libraries: string[] })[] }

const BLOCKED = ['on_plan', 'had_plan', 'had_trial', 'paid', 'full', 'not_allowed', 'for_life', 'paid_ahead', 'next'] as const
export type PlanBlocked = typeof BLOCKED[number]

/** Another plan, how it starts when the person starts it, or why they can't. starts_at is set when that is later. */
export type OfferedPlan = PlanOffer & { start: 'free' | 'trial' | 'pay' | null; blocked: PlanBlocked | null; starts_at: string | null }

export type OwnAccess = { server_id: number; state: MemberServerState; code: MemberAccessCode | null; url: string | null }

export type OwnMembership = {
  plan: PlanOffer
  status: MemberStatus
  started_at: string
  ends_at: string | null
  access_ends_at: string | null
  working: boolean
  access: OwnAccess[]
  /** What they pay, or null when they pay nothing. */
  price: PlanPrice | null
  /** How often they can choose to pay for the plan now. */
  pay_every: PlanPrice['every'][]
  /** The free plan they move to when this one ends. */
  next_plan_name: string | null
  /** Stripe takes the payments, until cancels_at when they cancelled. */
  by_stripe: boolean
  cancels_at: string | null
}

/** A payment page they opened, and whether they came back from it. */
export type OwnPayment = { plan_id: number; plan_name: string; returned: boolean }

export type OwnSubscription = { enabled: boolean; member: OwnMembership | null; payment: OwnPayment | null; plans: OfferedPlan[] }

const id = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 1
const text = (v: unknown): v is string => typeof v === 'string' && v !== ''
const oneOf = <T extends string>(list: readonly T[], v: unknown): v is T => (list as readonly unknown[]).includes(v)

/** Only a web address opens, never another kind of link. */
export function webAddress(value: unknown): string | null {
  if (!text(value)) return null
  try {
    const url = new URL(value)
    return ['http:', 'https:'].includes(url.protocol) && !url.username && !url.password ? url.href : null
  } catch {
    return null
  }
}

type RawServer = { server_id: number; server_name: string; service_type: string; libraries: string[] }

export function parsePlanOffer(value: unknown): PlanOffer {
  const p = value as { id: number; revision: number; servers: RawServer[] }
  if (!p || !id(p.id) || !id(p.revision) || !Array.isArray(p.servers) || p.servers.some((s) => !s || !id(s.server_id) || typeof s.server_name !== 'string' || !text(s.service_type) || !Array.isArray(s.libraries) || !s.libraries.every(text))) throw Error('Invalid plan')
  return {
    id: p.id, revision: p.revision,
    // The names stand in for the library IDs, which members don't get.
    values: parsePlanValues({ ...p, shown: true, max_members: null, servers: p.servers.map((s) => ({ ...s, library_ids: s.libraries })) }),
    servers: p.servers.map((s) => ({ id: s.server_id, server_nickname: s.server_name || 'A server', service_type: s.service_type, effective_active: true, libraries: [...s.libraries] })),
  }
}

function parseOfferedPlan(value: unknown): OfferedPlan {
  const p = value as OfferedPlan
  if (!p || (p.start === null ? !oneOf(BLOCKED, p.blocked) : !oneOf(['free', 'trial', 'pay'], p.start) || p.blocked !== null) || p.starts_at !== null && !text(p.starts_at)) throw Error('Invalid plan')
  return { ...parsePlanOffer(value), start: p.start, blocked: p.blocked, starts_at: p.starts_at }
}

function parseMembership(value: unknown): OwnMembership {
  const m = value as OwnMembership
  if (!m || !oneOf(MEMBER_STATUSES, m.status) || !text(m.started_at) || m.ends_at !== null && !text(m.ends_at) || m.access_ends_at !== null && !text(m.access_ends_at) || typeof m.working !== 'boolean' || !Array.isArray(m.pay_every) || !m.pay_every.every((e) => oneOf(['month', 'year'], e)) || m.next_plan_name !== null && !text(m.next_plan_name) || typeof m.by_stripe !== 'boolean' || m.cancels_at !== null && !text(m.cancels_at) || !Array.isArray(m.access) ||
    m.access.some((s) => !s || !id(s.server_id) || !oneOf(MEMBER_SERVER_STATES, s.state) || (s.state === 'attention') !== oneOf(MEMBER_ACCESS_CODES, s.code))) throw Error('Invalid subscription')
  return { plan: parsePlanOffer(m.plan), status: m.status, started_at: m.started_at, ends_at: m.ends_at, access_ends_at: m.access_ends_at, working: m.working, price: parsePrice(m.price), pay_every: [...m.pay_every], next_plan_name: m.next_plan_name, by_stripe: m.by_stripe, cancels_at: m.cancels_at,
    access: m.access.map((s) => ({ server_id: s.server_id, state: s.state, code: s.code, url: webAddress(s.url) })) }
}

function parsePayment(value: unknown): OwnPayment | null {
  if (value === null) return null
  const p = value as OwnPayment
  if (!p || !id(p.plan_id) || !text(p.plan_name) || typeof p.returned !== 'boolean') throw Error('Invalid payment')
  return { plan_id: p.plan_id, plan_name: p.plan_name, returned: p.returned }
}

export function parseOwnSubscription(value: unknown): OwnSubscription {
  const s = value as OwnSubscription
  if (!s || typeof s.enabled !== 'boolean' || !Array.isArray(s.plans)) throw Error('Invalid subscription')
  return { enabled: s.enabled, member: s.member === null ? null : parseMembership(s.member), payment: parsePayment(s.payment), plans: s.plans.map(parseOfferedPlan) }
}

export const OWN_SUBSCRIPTION_PATH = '/api/account/subscription'

export const fetchOwnSubscription = async (path: string) => parseOwnSubscription((await requestJson<{ data: unknown }>(path)).data)

/** Starts a free plan or a free trial, or moves to the free plan once the time they have runs out. MUM gives the access after this answers. */
export const startPlan = async (plan: PlanOffer) =>
  parseOwnSubscription((await requestJson<{ data: unknown }>(OWN_SUBSCRIPTION_PATH, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ plan_id: plan.id, plan_revision: plan.revision }) })).data)

/** Asks MUM to give what is still missing. */
export const retryOwnAccess = async () =>
  parseOwnSubscription((await requestJson<{ data: unknown }>(`${OWN_SUBSCRIPTION_PATH}/access`, { method: 'POST', retryAuthentication: false })).data)

/** The address of a page at Stripe, which only ever is a secure one. */
async function stripePage(path: string, body: object): Promise<string> {
  const { data } = await requestJson<{ data: { url: unknown } }>(`${OWN_SUBSCRIPTION_PATH}/${path}`, { method: 'POST', retryAuthentication: false, body: JSON.stringify(body) })
  const url = webAddress(data?.url)
  if (!url?.startsWith('https:')) throw Error('Stripe’s page couldn’t be opened')
  return url
}

/** Opens the page where someone pays for a plan. */
export const openPayPage = (plan: { id: number; revision: number }, every: PlanPrice['every']) => stripePage('checkout', { plan_id: plan.id, plan_revision: plan.revision, every })

/** Opens the page where someone changes their card, sees invoices or cancels. */
export const openPaymentsPage = () => stripePage('portal', {})

/** Looks for the payment after someone came back from Stripe. */
export const checkPayment = async () =>
  parseOwnSubscription((await requestJson<{ data: unknown }>(`${OWN_SUBSCRIPTION_PATH}/checkout/check`, { method: 'POST', retryAuthentication: false, body: '{}' })).data)

/** Reads what someone changed at Stripe after they came back from managing their payments. */
export const checkPaymentChanges = async () =>
  parseOwnSubscription((await requestJson<{ data: unknown }>(`${OWN_SUBSCRIPTION_PATH}/portal/check`, { method: 'POST', retryAuthentication: false, body: '{}' })).data)

/** Why a plan has no button, when the page doesn't already say it. */
export const BLOCKED_TEXT: Record<PlanBlocked, string | null> = {
  on_plan: null,
  for_life: null,
  next: null,
  paid_ahead: 'You still have time you paid your administrator for. Ask them to change your plan.',
  not_allowed: null,
  had_plan: 'You had this plan before. Ask your administrator to get it back.',
  had_trial: 'You already had your free trial. Ask your administrator for this plan.',
  paid: 'Ask your administrator for this plan.',
  full: 'Every place on this plan is taken.',
}

const ASK = 'Ask your administrator about it.'
const ATTENTION: Record<MemberAccessCode, (server: string) => string> = {
  no_account: (server) => `You have no account on ${server} yet. Link yours under Linked accounts, or ask your administrator for an invite.`,
  several_accounts: (server) => `You have more than one account on ${server}. ${ASK}`,
  turned_off: (server) => `Your access on ${server} is turned off. ${ASK}`,
  protected: (server) => `Your account on ${server} can only be changed by your administrator.`,
  server_unavailable: (server) => `${server} can’t be reached right now.`,
  busy: (server) => `${server} was busy.`,
  library_missing: () => `Some of the plan’s libraries are gone. ${ASK}`,
  libraries_fixed: (server) => `Your libraries on ${server} can only be changed there. ${ASK}`,
  refused: (server) => `${server} didn’t accept the change. ${ASK}`,
  uncertain: (server) => `${server} didn’t confirm the change yet.`,
  interrupted: (server) => `This stopped before ${server} was done.`,
  plex_home: (server) => `Your account on ${server} can only be changed by your administrator.`,
  invited: (server) => `Accept the invitation from ${server} in your email to get in.`,
}

/** Trying again can help with these; the others need the person or an administrator first. */
const RETRY: readonly MemberAccessCode[] = ['no_account', 'server_unavailable', 'busy', 'refused', 'uncertain', 'interrupted']
export const canRetry = (m: OwnMembership) => m.status !== 'ended' && !m.working && m.access.some((s) => s.code !== null && RETRY.includes(s.code))

/** What someone has on a server of their plan, or what is in the way. */
export function ownAccessText(m: OwnMembership, access: OwnAccess): { text: string; problem: boolean } {
  const server = m.plan.servers.find((s) => s.id === access.server_id)
  const name = server?.server_nickname ?? 'this server'
  if (m.status === 'ended') return { text: access.state === 'ended' ? 'Ended with your plan. Your history is kept.' : 'Ending with your plan', problem: false }
  if (access.code) return { text: ATTENTION[access.code](name), problem: true }
  if (access.state !== 'given') return { text: 'Getting your access ready…', problem: false }
  const all = m.plan.values.servers.find((s) => s.server_id === access.server_id)?.all_libraries
  return { text: all ? 'All libraries' : server?.libraries.join(', ') || 'Your libraries', problem: false }
}

/** What to do about a payment that is due, before the access ends on the date given. */
export function unpaidText(m: OwnMembership, until: string): string {
  const then = thenPlan(m)
  const what = m.by_stripe ? `The last payment didn’t go through. Update your card with “Manage payment” before ${until} to keep your access.`
    : m.pay_every.length ? `Pay for it before ${until} to keep your access.` : `You keep your access until ${until}. Ask your administrator to renew it.`
  return then ? `${what} Otherwise you move to ${then} then.` : what
}
