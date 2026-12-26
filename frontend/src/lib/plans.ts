import { requestJson } from '../util/apiClient'
import { liveTVServiceTypes, transcodePolicyServiceTypes } from './invitations'
import { limitsProblem, type RequestLimits } from './requestLimits'

/** What a plan gives on one server. */
export type PlanServer = {
  server_id: number
  all_libraries: boolean
  library_ids: string[]
  allow_downloads: boolean
  allow_4k_transcode: boolean
  allow_live_tv: boolean
}

/** amount is in the currency's smallest unit, such as cents. */
export type PlanPrice = { amount: number; currency: string; every: 'month' | 'year' }

export type PlanValues = {
  name: string
  description: string
  shown: boolean
  /** null is free. */
  price: PlanPrice | null
  /** What a monthly plan costs when it is paid every year instead, or null when it can't be. */
  year_amount: number | null
  /** null is for life; plans with a price renew. */
  length_days: number | null
  trial_days: number | null
  /** null is no limit. */
  max_members: number | null
  servers: PlanServer[]
  request_permissions: string[]
  request_limits: RequestLimits
}

export type Plan = PlanValues & {
  id: number
  revision: number
  plex_terms_accepted_at: string | null
  created_at: string
  updated_at: string
  archived_at: string | null
}

/** What the plan pages need to know about a media server. */
export type PlanServerInfo = { id: number; server_nickname: string; service_type: string; effective_active: boolean; color?: string; member_capacity?: unknown }

/** The types people can request, as named in the permissions. */
export const PLAN_REQUEST_TYPES = [
  { type: 'movies', label: 'Movies' },
  { type: 'series', label: 'TV shows' },
  { type: 'music', label: 'Music' },
  { type: '4k_movies', label: 'Movies in 4K' },
  { type: '4k_series', label: 'TV shows in 4K' },
] as const
export type PlanRequestType = typeof PLAN_REQUEST_TYPES[number]['type']

const PERMISSIONS: readonly string[] = PLAN_REQUEST_TYPES.flatMap(({ type }) => [`request_${type}`, `auto_approve_${type}`])

export const PLAN_NAME_MAX = 40
export const PLAN_DESCRIPTION_MAX = 300

const whole = (v: unknown, min: number, max: number): v is number => Number.isSafeInteger(v) && (v as number) >= min && (v as number) <= max
const optional = (v: unknown, max: number) => v === null || whole(v, 1, max)
const day = (v: unknown) => typeof v === 'string' && v !== ''

function parsePlanServer(value: unknown): PlanServer {
  const s = value as PlanServer
  if (!s || !whole(s.server_id, 1, Number.MAX_SAFE_INTEGER) || typeof s.all_libraries !== 'boolean' || !Array.isArray(s.library_ids) || !s.library_ids.every((id) => typeof id === 'string') ||
    typeof s.allow_downloads !== 'boolean' || typeof s.allow_4k_transcode !== 'boolean' || typeof s.allow_live_tv !== 'boolean') throw Error('Invalid plan')
  return { server_id: s.server_id, all_libraries: s.all_libraries, library_ids: [...s.library_ids], allow_downloads: s.allow_downloads, allow_4k_transcode: s.allow_4k_transcode, allow_live_tv: s.allow_live_tv }
}

const copyLimits = (l: RequestLimits): RequestLimits => ({ movie_limit: l.movie_limit, movie_days: l.movie_days, season_limit: l.season_limit, season_days: l.season_days, album_limit: l.album_limit, album_days: l.album_days })

const validPrice = (p: PlanPrice | null) => p === null || Boolean(p) && whole(p.amount, 1, 99_999_999) && /^[A-Z]{3}$/.test(p.currency) && (p.every === 'month' || p.every === 'year')
const validYearAmount = (p: Pick<PlanValues, 'price' | 'year_amount'>) => p.year_amount === null || whole(p.year_amount, 1, 99_999_999) && p.price?.every === 'month'

/** A price as it was sent, or null. */
export function parsePrice(p: PlanPrice | null): PlanPrice | null {
  if (!validPrice(p)) throw Error('Invalid price')
  return p && { amount: p.amount, currency: p.currency, every: p.every }
}

/** The plan an invite carries, as someone opening it sees it. */
export type InvitedPlan = Pick<PlanValues, 'name' | 'price' | 'year_amount' | 'length_days' | 'trial_days'> & {
  /** How many days they have to pay after joining, or null when they don't have to. */
  pay_within_days: number | null
}

export function parseInvitedPlan(value: unknown): InvitedPlan | null {
  if (value === null || value === undefined) return null
  // An invite remembered from before plans had yearly prices has none.
  const p = { ...value, year_amount: (value as InvitedPlan).year_amount ?? null } as InvitedPlan
  if (typeof p.name !== 'string' || !p.name || !validPrice(p.price) || !validYearAmount(p) || !optional(p.length_days, 3650) || !optional(p.trial_days, 90) || !optional(p.pay_within_days ?? null, 30)) throw Error('Invalid plan')
  return { name: p.name, price: parsePrice(p.price), year_amount: p.year_amount, length_days: p.length_days, trial_days: p.trial_days, pay_within_days: p.pay_within_days ?? null }
}

/** What a plan costs and gives. */
export function parsePlanValues(value: unknown): PlanValues {
  const p = value as PlanValues
  if (!p || typeof p.name !== 'string' || !p.name || typeof p.description !== 'string' || typeof p.shown !== 'boolean' ||
    !validPrice(p.price) || !validYearAmount(p) || !optional(p.length_days, 3650) || !optional(p.trial_days, 90) || !optional(p.max_members, 100_000) || !Array.isArray(p.servers) ||
    !Array.isArray(p.request_permissions) || !p.request_permissions.every((name) => PERMISSIONS.includes(name)) || !p.request_limits || limitsProblem(p.request_limits) !== null) throw Error('Invalid plan')
  return {
    name: p.name, description: p.description, shown: p.shown, price: parsePrice(p.price), year_amount: p.year_amount,
    length_days: p.length_days, trial_days: p.trial_days, max_members: p.max_members, servers: p.servers.map(parsePlanServer), request_permissions: [...p.request_permissions], request_limits: copyLimits(p.request_limits),
  }
}

export function parsePlan(value: unknown): Plan {
  const p = value as Plan
  const values = parsePlanValues(value)
  if (!whole(p.id, 1, Number.MAX_SAFE_INTEGER) || !whole(p.revision, 1, Number.MAX_SAFE_INTEGER) ||
    p.plex_terms_accepted_at !== null && !day(p.plex_terms_accepted_at) || !day(p.created_at) || !day(p.updated_at) || p.archived_at !== null && !day(p.archived_at)) throw Error('Invalid plan')
  return {
    ...values, id: p.id, revision: p.revision, plex_terms_accepted_at: p.plex_terms_accepted_at, created_at: p.created_at, updated_at: p.updated_at, archived_at: p.archived_at,
  }
}

/** How many digits a currency has after the point: 2 for dollars, 0 for yen. */
const digitsOf = (currency: string) => new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2

/** A typed price in the currency's smallest unit, or null when it isn't one. A comma works as the point. */
export function amountOf(text: string, currency: string): number | null {
  const match = /^(\d{1,8})(?:[.,](\d+))?$/.exec(text.trim())
  const digits = digitsOf(currency)
  const cents = match?.[2] ?? ''
  if (!match || cents.length > digits) return null
  const amount = Number(match[1] + cents.padEnd(digits, '0'))
  return whole(amount, 1, 99_999_999) ? amount : null
}

/** An amount as it is typed: 500 cents is "5", 499 is "4.99". */
export function amountText(amount: number, currency: string): string {
  const digits = digitsOf(currency), unit = 10 ** digits
  return amount % unit === 0 ? String(amount / unit) : (amount / unit).toFixed(digits)
}

/** "$5" or "$4.99", as the reader's language writes it. */
export function formatPrice(price: PlanPrice, locale?: string): string {
  const digits = digitsOf(price.currency), unit = 10 ** digits
  return new Intl.NumberFormat(locale, { style: 'currency', currency: price.currency, minimumFractionDigits: price.amount % unit === 0 ? 0 : digits }).format(price.amount / unit)
}

/** What the plan costs every month or year, or null when it can't be paid that often. */
export const priceEvery = (plan: Pick<PlanValues, 'price' | 'year_amount'>, every: PlanPrice['every']): PlanPrice | null =>
  plan.price?.every === every ? plan.price : plan.price && every === 'year' && plan.year_amount !== null ? { ...plan.price, amount: plan.year_amount, every } : null

/** "$5 per month". */
export const formatRate = (price: PlanPrice, locale?: string) => `${formatPrice(price, locale)} per ${price.every}`

export type PlanForm = {
  name: string
  description: string
  shown: boolean
  paid: boolean
  /** As typed. */
  price: string
  currency: string
  every: 'month' | 'year'
  /** The yearly price of a monthly plan as typed; empty is none. */
  yearPrice: string
  lengthDays: number | null
  trialDays: number | null
  maxMembers: number | null
  servers: PlanServer[]
  permissions: string[]
  unlimited: boolean
  limits: RequestLimits
  acceptPlexTerms: boolean
}

const NO_LIMITS: RequestLimits = { movie_limit: null, movie_days: 7, season_limit: null, season_days: 7, album_limit: null, album_days: 7 }
const isUnlimited = (l: RequestLimits) => l.movie_limit === null && l.season_limit === null && l.album_limit === null

/** The form of a saved plan, or of a new one. */
export function planForm(plan?: Plan): PlanForm {
  if (!plan) {
    return { name: '', description: '', shown: true, paid: false, price: '', currency: 'USD', every: 'month', yearPrice: '', lengthDays: null, trialDays: null, maxMembers: null, servers: [],
      permissions: ['request_movies', 'request_series'], unlimited: true, limits: { ...NO_LIMITS }, acceptPlexTerms: false }
  }
  return { name: plan.name, description: plan.description, shown: plan.shown, paid: plan.price !== null, price: plan.price ? amountText(plan.price.amount, plan.price.currency) : '',
    currency: plan.price?.currency ?? 'USD', every: plan.price?.every ?? 'month', yearPrice: plan.price && plan.year_amount !== null ? amountText(plan.year_amount, plan.price.currency) : '', lengthDays: plan.length_days, trialDays: plan.trial_days, maxMembers: plan.max_members,
    servers: plan.servers, permissions: plan.request_permissions, unlimited: isUnlimited(plan.request_limits), limits: plan.request_limits, acceptPlexTerms: false }
}

const asksYearPrice = (form: PlanForm) => form.paid && form.every === 'month' && form.yearPrice.trim() !== ''

/** The plan the form describes. A price that isn't complete counts as nothing, so check planProblem before saving. */
export function planValues(form: PlanForm): PlanValues & { accept_plex_terms: boolean } {
  return {
    name: form.name.trim(), description: form.description.trim(), shown: form.shown,
    price: form.paid ? { amount: amountOf(form.price, form.currency) ?? 0, currency: form.currency, every: form.every } : null,
    year_amount: asksYearPrice(form) ? amountOf(form.yearPrice, form.currency) : null,
    length_days: form.paid ? null : form.lengthDays, trial_days: form.paid ? form.trialDays : null, max_members: form.maxMembers,
    servers: form.servers, request_permissions: [...form.permissions].sort(),
    request_limits: form.unlimited ? { ...form.limits, movie_limit: null, season_limit: null, album_limit: null } : copyLimits(form.limits),
    accept_plex_terms: form.acceptPlexTerms,
  }
}

const written = (form: PlanForm) => JSON.stringify(form, (_, v: unknown) => (Number.isNaN(v) ? 'empty' : v))
export const planChanged = (form: PlanForm, saved: PlanForm) => written(form) !== written(saved)

/** Whether the plan charges for a Plex server. */
export const chargesForPlex = (form: PlanForm, servers: readonly PlanServerInfo[]) =>
  form.paid && form.servers.some((s) => servers.find((o) => o.id === s.server_id)?.service_type.toLowerCase() === 'plex')

/** What still has to be filled in or corrected, or null. accepted: the Plex warning was accepted before. */
export function planProblem(form: PlanForm, servers: readonly PlanServerInfo[], accepted: boolean): string | null {
  const name = form.name.trim()
  if (!name || [...name].length > PLAN_NAME_MAX) return `Give the plan a name of up to ${PLAN_NAME_MAX} characters.`
  if ([...form.description.trim()].length > PLAN_DESCRIPTION_MAX) return `The description can have up to ${PLAN_DESCRIPTION_MAX} characters.`
  if (form.paid && amountOf(form.price, form.currency) === null) return 'Give a price, such as 5 or 4.99.'
  if (asksYearPrice(form) && amountOf(form.yearPrice, form.currency) === null) return 'Give a yearly price, such as 50, or leave it empty.'
  if (form.paid && !optional(form.trialDays, 90)) return 'A free trial lasts 1 to 90 days.'
  if (!form.paid && !optional(form.lengthDays, 3650)) return 'A plan lasts 1 to 3,650 days.'
  if (!optional(form.maxMembers, 100_000)) return 'A plan has 1 to 100,000 places.'
  if (!form.servers.length) return 'Choose at least one server.'
  const empty = form.servers.find((s) => !s.all_libraries && !s.library_ids.length)
  if (empty) return `Choose the libraries on ${serverName(empty, servers)}.`
  if (chargesForPlex(form, servers) && !accepted && !form.acceptPlexTerms) return 'Accept the warning about charging for Plex first.'
  return form.unlimited ? null : limitsProblem(form.limits)
}

/** Turns requesting or automatic approval of a type on or off. Approval needs requesting, so they follow each other. */
export function toggleRequestType(permissions: readonly string[], type: PlanRequestType, what: 'request' | 'auto', on: boolean): string[] {
  const request = `request_${type}`, auto = `auto_approve_${type}`
  const changed = what === 'request' && on ? [request] : [request, auto]
  const rest = permissions.filter((p) => !changed.includes(p))
  const added = what === 'request' ? (on ? [request] : []) : on ? [request, auto] : [request]
  return [...rest, ...added].sort()
}

/** What a server gives when it is added to a plan, by what its service supports. */
export function newPlanServer(server: PlanServerInfo): PlanServer {
  const kind = server.service_type.toLowerCase()
  return { server_id: server.id, all_libraries: kind === 'romm', library_ids: [], allow_downloads: kind === 'romm', allow_4k_transcode: true, allow_live_tv: false }
}

const serverName = (s: PlanServer, servers: readonly PlanServerInfo[]) => servers.find((o) => o.id === s.server_id)?.server_nickname ?? 'a server'
const count = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

/** "Downloads", or "Downloads on Home" when only some of the servers that could have it do. */
function sharedLine(label: string, all: readonly PlanServer[], has: (s: PlanServer) => boolean, servers: readonly PlanServerInfo[]): string[] {
  const on = all.filter(has)
  if (!on.length) return []
  return [on.length === all.length ? label : `${label} on ${on.map((s) => serverName(s, servers)).join(', ')}`]
}

/** The lines under a plan's price, as members read them. */
export function planHighlights(plan: PlanValues, servers: readonly PlanServerInfo[]): string[] {
  const lines: string[] = []
  const kind = (s: PlanServer) => servers.find((o) => o.id === s.server_id)?.service_type.toLowerCase() ?? ''
  const all = plan.servers.filter((s) => s.all_libraries)
  if (plan.servers.length && all.length === plan.servers.length) lines.push('All libraries')
  else if (!all.length) lines.push(...(plan.servers.length ? [count(plan.servers.reduce((n, s) => n + s.library_ids.length, 0), 'library').replace(/ys$/, 'ies')] : []))
  else lines.push(['All libraries on ' + all.map((s) => serverName(s, servers)).join(' and '), ...plan.servers.filter((s) => !s.all_libraries).map((s) => `${s.library_ids.length} on ${serverName(s, servers)}`)].join(', '))
  lines.push(...sharedLine('Downloads', plan.servers, (s) => s.allow_downloads, servers))
  lines.push(...sharedLine('Live TV', plan.servers.filter((s) => liveTVServiceTypes.includes(kind(s))), (s) => s.allow_live_tv, servers))
  lines.push(...sharedLine('4K transcoding', plan.servers.filter((s) => transcodePolicyServiceTypes.includes(kind(s))), (s) => s.allow_4k_transcode, servers))

  const may = (type: string) => plan.request_permissions.includes(`request_${type}`)
  const l = plan.request_limits
  const requests = (on: boolean, limit: number | null, days: number, word: string) => {
    if (on) lines.push(limit === null ? `Unlimited ${word} requests` : `${count(limit, `${word} request`)} ${days === 1 ? 'a day' : `every ${days} days`}`)
  }
  requests(may('movies') || may('4k_movies'), l.movie_limit, l.movie_days, 'movie')
  requests(may('series') || may('4k_series'), l.season_limit, l.season_days, 'season')
  requests(may('music'), l.album_limit, l.album_days, 'album')
  if (may('4k_movies') || may('4k_series')) lines.push(may('4k_movies') && may('4k_series') ? 'Movies and shows in 4K' : may('4k_movies') ? 'Movies in 4K' : 'TV shows in 4K')
  const types = PLAN_REQUEST_TYPES.filter(({ type }) => may(type))
  if (types.length && types.every(({ type }) => plan.request_permissions.includes(`auto_approve_${type}`))) lines.push('Requests approved automatically')
  if (plan.trial_days !== null) lines.push(`${count(plan.trial_days, 'day')} free first`)
  return lines
}

/** What follows the price: "per month", "for life" or "for 7 days". */
export const planTerm = (plan: Pick<PlanValues, 'price' | 'length_days'>) => (plan.price ? `per ${plan.price.every}` : plan.length_days === null ? 'for life' : `for ${count(plan.length_days, 'day')}`)

/** What a plan costs: "$5 per month or $50 per year", or "Free for life". */
export function priceText(plan: Pick<PlanValues, 'price' | 'year_amount' | 'length_days'>): string {
  if (!plan.price) return `Free ${planTerm(plan)}`
  const year = plan.price.every === 'month' ? priceEvery(plan, 'year') : null
  return year ? `${formatRate(plan.price)} or ${formatRate(year)}` : formatRate(plan.price)
}

/** What someone joining pays: "Free for 7 days, then $5 per month", "$5 per month" or "Free for life". */
export function joinTerms(plan: Pick<PlanValues, 'price' | 'year_amount' | 'length_days' | 'trial_days'>): string {
  const price = priceText(plan)
  return !plan.price || plan.trial_days === null ? price : `Free for ${count(plan.trial_days, 'day')}, then ${price}`
}

/** When someone who accepted an invite has to pay, or null when they don't have to. */
export const payAfterJoining = (plan: InvitedPlan): string | null =>
  plan.pay_within_days === null ? null : `Sign in to MUM within ${count(plan.pay_within_days, 'day')} and pay under Subscription in your account to keep it.`

export const PLANS_PATH = '/api/plans'

/** payments is whether people can pay through Stripe. */
export type PlanList = { plans: Plan[]; currencies: string[]; payments: boolean }

export async function fetchPlans(path: string): Promise<PlanList> {
  const { data } = await requestJson<{ data: PlanList }>(path)
  if (!data || !Array.isArray(data.plans) || !Array.isArray(data.currencies) || !data.currencies.every((c) => typeof c === 'string') || typeof data.payments !== 'boolean') throw Error('Invalid plans')
  return { plans: data.plans.map(parsePlan), currencies: data.currencies, payments: data.payments }
}

/** Saves the form as a new plan, or over the plan it was opened from. */
export async function savePlan(form: PlanForm, saved?: { id: number; revision: number }): Promise<Plan> {
  const values = planValues(form)
  const { data } = await requestJson<{ data: unknown }>(saved ? `${PLANS_PATH}/${saved.id}` : PLANS_PATH, {
    method: saved ? 'PUT' : 'POST', retryAuthentication: false, body: JSON.stringify(saved ? { ...values, revision: saved.revision } : values),
  })
  return parsePlan(data)
}

export async function setPlanArchived(plan: { id: number; revision: number }, archived: boolean): Promise<Plan> {
  const { data } = await requestJson<{ data: unknown }>(`${PLANS_PATH}/${plan.id}/${archived ? 'archive' : 'restore'}`, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ revision: plan.revision }) })
  return parsePlan(data)
}
