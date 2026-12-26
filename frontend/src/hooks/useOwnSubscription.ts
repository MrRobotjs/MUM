import useSWR from 'swr'
import { fetchOwnSubscription, OWN_SUBSCRIPTION_PATH, type OwnSubscription } from '../lib/ownSubscription'

/** The signed-in person's plan and the ones they can start. Read again every moment while their access is being changed or a payment is looked for. */
export const useOwnSubscription = (on = true) =>
  useSWR<OwnSubscription>(on ? OWN_SUBSCRIPTION_PATH : null, fetchOwnSubscription, { refreshInterval: (own) => (own?.member?.working ? 1500 : own?.payment?.returned ? 2500 : own?.payment ? 15000 : 0) })
