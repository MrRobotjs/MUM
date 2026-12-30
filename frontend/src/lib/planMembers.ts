import { requestJson } from '../util/apiClient'
import type { MUMAccountOption } from './mumAccounts'
import { parsePrice, type PlanPrice } from './plans'

export const MEMBER_ACCESS_CODES = ['no_account', 'several_accounts', 'turned_off', 'protected', 'server_unavailable', 'busy', 'library_missing', 'libraries_fixed', 'refused', 'uncertain', 'interrupted', 'plex_home', 'invited'] as const
export type MemberAccessCode = typeof MEMBER_ACCESS_CODES[number]
export const MEMBER_SERVER_STATES = ['pending', 'working', 'given', 'attention', 'ended'] as const
export type MemberServerState = typeof MEMBER_SERVER_STATES[number]
export const MEMBER_STATUSES = ['trial', 'active', 'lifetime', 'payment_due', 'ended'] as const
export type MemberStatus = typeof MEMBER_STATUSES[number]

/** What the plan added for a member on one server. What they already had isn't in it. */
export type MemberGiven = { all_libraries: boolean; library_ids: string[]; allow_downloads: boolean; allow_4k_transcode: boolean; allow_live_tv: boolean }

export type MemberServer = {
  server_id: number
  server_name: string
  service_type: string
  state: MemberServerState
  /** Why it needs attention. */
  code: MemberAccessCode | null
  given: MemberGiven
  /** Their account is off because the plan ended. */
  turned_off: boolean
  /** They were also removed from Plex. */
  removed: boolean
  updated_at: string
}

/** A person on a plan. */
export type PlanMember = {
  id: number
  revision: number
  user_uuid: string
  name: string
  plan_id: number
  plan_name: string
  status: MemberStatus
  started_at: string
  /** null is for life. */
  ends_at: string | null
  /** The same, or later during a grace period. */
  access_ends_at: string | null
  /** What they pay, or null when they pay nothing. */
  price: PlanPrice | null
  /** The free plan they move to when this one ends. */
  next_plan_name: string | null
  /** Ending the plan ends everything they have on its servers. */
  ends_all_access: boolean
  /** Many plans ended at once, so this ending waits for an administrator. */
  held: boolean
  /** Stripe takes the payments, until cancels_at when they cancelled. */
  by_stripe: boolean
  cancels_at: string | null
  /** Their subscription in the Stripe dashboard. */
  stripe_url: string | null
  /** Stripe doesn't know the subscription. */
  stripe_missing: boolean
  /** MUM is changing their access right now. */
  working: boolean
  /** The person looking may change it. */
  can_change: boolean
  servers: MemberServer[]
}

const id = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 1
const text = (v: unknown): v is string => typeof v === 'string' && v !== ''
const oneOf = <T extends string>(list: readonly T[], v: unknown): v is T => (list as readonly unknown[]).includes(v)

function parseMemberServer(value: unknown): MemberServer {
  const s = value as MemberServer, g = s?.given
  if (!s || !id(s.server_id) || typeof s.server_name !== 'string' || !text(s.service_type) || !oneOf(MEMBER_SERVER_STATES, s.state) || (s.state === 'attention') !== oneOf(MEMBER_ACCESS_CODES, s.code) || !text(s.updated_at) || typeof s.turned_off !== 'boolean' || typeof s.removed !== 'boolean' ||
    !g || !Array.isArray(g.library_ids) || !g.library_ids.every(text) || [g.all_libraries, g.allow_downloads, g.allow_4k_transcode, g.allow_live_tv].some((v) => typeof v !== 'boolean')) throw Error('Invalid plan member')
  return { server_id: s.server_id, server_name: s.server_name, service_type: s.service_type, state: s.state, code: s.state === 'attention' ? s.code : null, turned_off: s.turned_off, removed: s.removed, updated_at: s.updated_at,
    given: { all_libraries: g.all_libraries, library_ids: [...g.library_ids], allow_downloads: g.allow_downloads, allow_4k_transcode: g.allow_4k_transcode, allow_live_tv: g.allow_live_tv } }
}

export function parsePlanMember(value: unknown): PlanMember {
  const m = value as PlanMember
  if (!m || !id(m.id) || !id(m.revision) || !text(m.user_uuid) || typeof m.name !== 'string' || !id(m.plan_id) || !text(m.plan_name) || !oneOf(MEMBER_STATUSES, m.status) || !text(m.started_at) ||
    m.next_plan_name !== null && !text(m.next_plan_name) || m.ends_at !== null && !text(m.ends_at) || m.access_ends_at !== null && !text(m.access_ends_at) || typeof m.ends_all_access !== 'boolean' || typeof m.held !== 'boolean' || typeof m.working !== 'boolean' ||
    typeof m.by_stripe !== 'boolean' || typeof m.can_change !== 'boolean' || typeof m.stripe_missing !== 'boolean' || m.cancels_at !== null && !text(m.cancels_at) || m.stripe_url !== null && !(text(m.stripe_url) && m.stripe_url.startsWith('https://dashboard.stripe.com/')) || !Array.isArray(m.servers)) throw Error('Invalid plan member')
  return { id: m.id, revision: m.revision, user_uuid: m.user_uuid, name: m.name || 'Unnamed account', plan_id: m.plan_id, plan_name: m.plan_name, status: m.status, started_at: m.started_at, ends_at: m.ends_at,
    access_ends_at: m.access_ends_at, price: parsePrice(m.price), next_plan_name: m.next_plan_name, ends_all_access: m.ends_all_access, held: m.held, by_stripe: m.by_stripe, cancels_at: m.cancels_at, stripe_url: m.stripe_url, stripe_missing: m.stripe_missing, can_change: m.can_change, working: m.working, servers: m.servers.map(parseMemberServer) }
}

/** What the date of someone's access means, such as "Renews" or "Free until". */
export function untilLabel(m: { status: MemberStatus; by_stripe: boolean; cancels_at: string | null }): string {
  if (m.status === 'ended') return 'Ended'
  if (m.status === 'payment_due') return 'Access ends'
  if (m.by_stripe && m.cancels_at === null) return m.status === 'trial' ? 'First payment' : 'Renews'
  return m.status === 'trial' ? 'Free until' : m.by_stripe ? 'Cancelled, ends' : 'Until'
}

/** The plan they move to when this one ends, once it is known to end: a plan that renews has none. */
export const thenPlan = (m: { status: MemberStatus; by_stripe: boolean; cancels_at: string | null; next_plan_name: string | null }): string | null =>
  m.status === 'ended' || m.by_stripe && m.cancels_at === null && m.status !== 'payment_due' ? null : m.next_plan_name

/** How many people are on a plan, and what comes in every month from those who pay and keep paying. */
export function memberTotals(members: readonly PlanMember[]): { members: number; trial: number; due: number; income: PlanPrice[] } {
  const on = members.filter((m) => m.status !== 'ended')
  const monthly = new Map<string, number>()
  for (const m of on) {
    if (m.status !== 'active' || !m.price || m.cancels_at !== null) continue
    monthly.set(m.price.currency, (monthly.get(m.price.currency) ?? 0) + (m.price.every === 'year' ? m.price.amount / 12 : m.price.amount))
  }
  return { members: on.length, trial: on.filter((m) => m.status === 'trial').length, due: on.filter((m) => m.status === 'payment_due').length,
    income: [...monthly].sort((a, b) => b[1] - a[1]).map(([currency, amount]) => ({ amount: Math.round(amount), currency, every: 'month' })) }
}

export const PLAN_MEMBERS_PATH = '/api/plan-members'
export const planMembersPath = (user?: string) => (user ? `${PLAN_MEMBERS_PATH}?user=${encodeURIComponent(user)}` : PLAN_MEMBERS_PATH)

export async function fetchPlanMembers(path: string): Promise<PlanMember[]> {
  const { data } = await requestJson<{ data: { members: unknown[] } }>(path)
  if (!data || !Array.isArray(data.members)) throw Error('Invalid plan members')
  return data.members.map(parsePlanMember)
}

/** One person's plan, whether they see subscriptions at all, and whether the person looking may change both. */
export type UserSubscription = { member: PlanMember | null; shown: boolean; can_manage: boolean }

export async function fetchUserSubscription(user: string): Promise<UserSubscription> {
  const { data } = await requestJson<{ data: { members: unknown[]; shown: unknown; can_manage: unknown } }>(planMembersPath(user))
  if (!data || !Array.isArray(data.members) || typeof data.shown !== 'boolean' || typeof data.can_manage !== 'boolean') throw Error('Invalid subscription')
  return { member: data.members.length ? parsePlanMember(data.members[0]) : null, shown: data.shown, can_manage: data.can_manage }
}

/** Why someone keeps seeing subscriptions, or can't have them. */
export const KEPT_REASONS = ['on_plan', 'administrator', 'no_mum_account', 'ranks_above'] as const
export type ShownChange = { changed: string[]; kept: { user_uuid: string; reason: typeof KEPT_REASONS[number] }[] }

/** Shows or hides the Subscription page, plans and prices for people. */
export async function showSubscriptions(users: readonly string[], shown: boolean): Promise<ShownChange> {
  const { data } = await requestJson<{ data: ShownChange }>('/api/users/subscriptions/shown', { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ user_uuids: users, shown }) })
  if (!data || !Array.isArray(data.changed) || !data.changed.every(text) || !Array.isArray(data.kept) || !data.kept.every((k) => k && text(k.user_uuid) && oneOf(KEPT_REASONS, k.reason))) throw Error('Invalid subscription change')
  return data
}

const people = (n: number) => (n === 1 ? '1 person' : `${n} people`)

/** What changed for the chosen people, and who was left out. */
export function shownMessage({ changed, kept }: ShownChange, shown: boolean): string {
  const count = (reason: typeof KEPT_REASONS[number]) => kept.filter((k) => k.reason === reason).length
  const onPlan = count('on_plan'), staff = count('administrator'), noAccount = count('no_mum_account'), above = count('ranks_above')
  return [
    changed.length ? `Subscriptions are ${shown ? 'shown to' : 'hidden from'} ${people(changed.length)}.` : kept.length ? 'Nothing was changed.' : `Subscriptions were already ${shown ? 'shown' : 'hidden'}.`,
    onPlan ? `${people(onPlan)} on a plan still ${onPlan === 1 ? 'sees' : 'see'} them. End the plan first to hide them.` : '',
    staff ? `${staff === 1 ? '1 administrator always sees' : `${staff} administrators always see`} them.` : '',
    noAccount ? `${people(noAccount)} without a MUM account ${noAccount === 1 ? 'was' : 'were'} left out.` : '',
    above ? `${people(above)} whose highest role isn’t below yours ${above === 1 ? 'was' : 'were'} left out.` : '',
  ].filter(Boolean).join(' ')
}

/** Who can be put on a plan: people who aren't on one, within the reach of the person looking. */
export async function fetchAddablePeople(): Promise<MUMAccountOption[]> {
  const { data } = await requestJson<{ data: { user_uuid: string; name: string; email: string | null }[] }>(`${PLAN_MEMBERS_PATH}/people`)
  if (!Array.isArray(data) || !data.every((p) => text(p?.user_uuid) && typeof p.name === 'string')) throw Error('Invalid list of people')
  return data.map((p) => ({ uuid: p.user_uuid, displayName: p.name || 'Unnamed account', username: null, email: p.email, avatarUrl: null, userType: 'local' }))
}

const send = (path: string, body: object) => requestJson<{ data: unknown }>(path, { method: 'POST', retryAuthentication: false, body: JSON.stringify(body) })

/** Puts a person on a plan, for its length, in its free trial or for life. MUM gives the access after this answers. */
export const addPlanMember = async (user: string, plan: { id: number; revision: number }, { forLife = false, trial = false, endsAll = false, every }: { forLife?: boolean; trial?: boolean; endsAll?: boolean; every?: PlanPrice['every'] }) =>
  parsePlanMember((await send(PLAN_MEMBERS_PATH, { user_uuid: user, plan_id: plan.id, plan_revision: plan.revision, for_life: forLife, trial, ends_all_access: endsAll, every })).data)

/** Moves a member to another plan now. MUM gives the new access after this answers, and then takes what only the old plan gave. */
export const changeMemberPlan = async (member: PlanMember, plan: { id: number; revision: number }, { forLife = false, trial = false, every }: { forLife?: boolean; trial?: boolean; every?: PlanPrice['every'] }) =>
  parsePlanMember((await send(`${PLAN_MEMBERS_PATH}/${member.id}/change`, { revision: member.revision, plan_id: plan.id, plan_revision: plan.revision, for_life: forLife, trial, every })).data)

/** Gives what is still missing, or takes what is left once the plan ended, and checks what couldn't be confirmed. */
export const giveMemberAccess = async (member: PlanMember) => parsePlanMember((await send(`${PLAN_MEMBERS_PATH}/${member.id}/access`, { revision: member.revision })).data)

export const removePlanMember = async (member: PlanMember) => { await send(`${PLAN_MEMBERS_PATH}/${member.id}/remove`, { revision: member.revision }) }

/** One more month, year or length of the plan. It gives the access back when it had ended. */
export const renewPlanMember = async (member: PlanMember, every?: PlanPrice['every']) => parsePlanMember((await send(`${PLAN_MEMBERS_PATH}/${member.id}/renew`, { revision: member.revision, every })).data)

/** Ends the plan and its access now, without a grace period. */
export const endPlanMember = async (member: PlanMember) => parsePlanMember((await send(`${PLAN_MEMBERS_PATH}/${member.id}/end`, { revision: member.revision })).data)

/** Lets the endings go on that MUM held because there were many at once. */
export const endHeldMembers = async (members: PlanMember[]) => { await send(`${PLAN_MEMBERS_PATH}/end-held`, { members: members.map(({ id, revision }) => ({ id, revision })) }) }

/** Why a server needs attention and what to do about it. */
const ATTENTION: Record<MemberAccessCode, (server: string) => string> = {
  no_account: (server) => `They have no account on ${server}. Invite them or link their account, then give access again.`,
  several_accounts: (server) => `They have more than one account on ${server}, so MUM can’t tell which one to use.`,
  turned_off: (server) => `Their access on ${server} is turned off or not accepted yet. Turn it on first, then give access again.`,
  protected: (server) => `Their account on ${server} is protected, so MUM left it alone.`,
  server_unavailable: (server) => `${server} couldn’t be read. Give access again once it’s back.`,
  busy: (server) => `Other work was going on with ${server}. Give access again in a moment.`,
  library_missing: (server) => `A library of the plan is gone from ${server}. Change the plan’s libraries.`,
  libraries_fixed: (server) => `They can’t see every library of the plan on ${server}, and MUM can’t change that for them. Change it on ${server} itself, then give access again.`,
  refused: (server) => `${server} didn’t accept the change. Give access again, or change it on their user page.`,
  uncertain: (server) => `${server} didn’t confirm the change. Give access again to check; nothing is sent twice.`,
  interrupted: (server) => `This stopped before ${server} was done. Give access again to finish.`,
  plex_home: (server) => `They’re in your Plex Home, so MUM left ${server} alone.`,
  invited: (server) => `They still have an open invitation to ${server}.`,
}

/** The same once the plan ended and the access is being taken. */
const STILL_THERE: Partial<Record<MemberAccessCode, (server: string) => string>> = {
  protected: (server) => `Their account on ${server} is protected, so they keep their access.`,
  plex_home: (server) => `They’re in your Plex Home, so they keep their access on ${server}.`,
  server_unavailable: (server) => `${server} couldn’t be reached, so they still have access. MUM keeps trying.`,
  busy: (server) => `Other work was going on with ${server}, so they still have access. MUM tries again in a moment.`,
  refused: (server) => `${server} didn’t accept the change, so they still have access. Try again, or change it on their user page.`,
  uncertain: (server) => `${server} didn’t confirm the change. MUM checks again in a moment.`,
  interrupted: (server) => `This stopped before ${server} was done. MUM tries again by itself.`,
  invited: (server) => `They still have an open invitation to ${server}. MUM ends their access once it’s accepted; cancel it to be sure.`,
}

export const awaitingAcceptance = (member: PlanMember, server: MemberServer) =>
  member.status !== 'ended' && server.code === 'invited'

export const memberNeeds = (member: PlanMember): { server: MemberServer; text: string }[] =>
  member.servers.flatMap((server) => (server.code && !awaitingAcceptance(member, server) ? [{ server, text: ((member.status === 'ended' && STILL_THERE[server.code]) || ATTENTION[server.code])(server.server_name) }] : []))

/** How a server of the membership stands, when nothing is wrong there. */
export function serverText(member: PlanMember, server: MemberServer): string {
  if (awaitingAcceptance(member, server)) return 'Access starts when they accept the invitation.'
  if (server.state === 'ended') return server.removed ? 'Access turned off and removed from Plex' : server.turned_off ? 'Access turned off' : 'What the plan added was taken back'
  if (member.status !== 'ended') return server.state === 'given' ? givenText(server) : 'Giving access…'
  return member.held ? 'Still has access until you decide' : member.working ? 'Ending access…' : 'Still has access'
}

/** What the plan added on a server, such as "2 libraries, downloads". */
export function givenText(server: MemberServer): string {
  const g = server.given
  const parts = [
    g.all_libraries ? 'all libraries' : g.library_ids.length ? `${g.library_ids.length} ${g.library_ids.length === 1 ? 'library' : 'libraries'}` : '',
    g.allow_downloads ? 'downloads' : '', g.allow_live_tv ? 'Live TV' : '', g.allow_4k_transcode ? '4K transcoding' : '',
  ].filter(Boolean)
  if (parts.length) return `${server.code === 'invited' ? 'Includes' : 'Added'} ${parts.join(', ')}`
  return server.state === 'given' ? 'They already had everything' : ''
}
