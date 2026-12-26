import { requestJson } from '../util/apiClient'

export const STRIPE_PROBLEMS = ['refused', 'permission', 'key_lost'] as const
export type StripeProblem = typeof STRIPE_PROBLEMS[number]

/** How Stripe is connected. The key itself is never sent back. */
export type StripeSettings = {
  connected: boolean
  /** A live key takes real payments; a test key only Stripe's test cards. */
  live: boolean
  test_payments: boolean
  problem: StripeProblem | null
  /** How many people pay through Stripe. */
  paying: number
  revision: number
  /** People can sign in to MUM with their media server account. */
  service_sign_in: boolean
}

export const STRIPE_SETTINGS_PATH = '/api/settings/subscriptions/stripe'

/** Where a restricted key is made, and what it has to be allowed to write. */
export const STRIPE_KEYS_URL = 'https://dashboard.stripe.com/apikeys/create'
export const STRIPE_KEY_PERMISSIONS = ['Checkout Sessions', 'Subscriptions', 'Customer portal'] as const

export const STRIPE_PROBLEM_TEXT: Record<StripeProblem, string> = {
  refused: 'Stripe doesn’t accept the key any more. Replace it so people can pay.',
  permission: 'The key is missing a permission. Replace it with one that has all of them.',
  key_lost: 'MUM can’t read the saved key any more. Enter it again.',
}

export function parseStripeSettings(value: unknown): StripeSettings {
  const v = value as StripeSettings
  if (!v || [v.connected, v.live, v.test_payments, v.service_sign_in].some((b) => typeof b !== 'boolean') || v.problem !== null && !STRIPE_PROBLEMS.includes(v.problem) ||
    !Number.isSafeInteger(v.paying) || v.paying < 0 || !Number.isSafeInteger(v.revision) || v.revision < 1) throw Error('Invalid Stripe settings')
  return { connected: v.connected, live: v.live, test_payments: v.test_payments, problem: v.problem, paying: v.paying, revision: v.revision, service_sign_in: v.service_sign_in }
}

/** What is wrong with a typed key, or null. */
export function stripeKeyProblem(key: string): string | null {
  const typed = key.trim()
  if (/^pk_/.test(typed)) return 'This is a publishable key. MUM needs a restricted key, which starts with rk_.'
  return /^(rk|sk)_(test|live)_[A-Za-z0-9_]{10,240}$/.test(typed) ? null : 'A key from Stripe starts with rk_live_ or rk_test_.'
}
export const isTestKey = (key: string) => /^(rk|sk)_test_/.test(key.trim())

const read = async (request: Promise<{ data: unknown }>) => parseStripeSettings((await request).data)

export const fetchStripeSettings = (path: string) => read(requestJson<{ data: unknown }>(path))

/** Saves a new key after Stripe accepted it, or only whether test cards work. */
export const saveStripeSettings = (settings: StripeSettings, { key, testPayments }: { key?: string; testPayments: boolean }) =>
  read(requestJson<{ data: unknown }>(STRIPE_SETTINGS_PATH, { method: 'PUT', retryAuthentication: false, body: JSON.stringify({ revision: settings.revision, ...(key ? { api_key: key.trim() } : {}), test_payments: testPayments }) }))

export const disconnectStripe = (settings: StripeSettings) =>
  read(requestJson<{ data: unknown }>(`${STRIPE_SETTINGS_PATH}/disconnect`, { method: 'POST', retryAuthentication: false, body: JSON.stringify({ revision: settings.revision }) }))
