import { useState } from 'react'
import { useAlerts } from '../contexts'

/** Leaves for one of Stripe's pages, which leads back to the account's Subscription tab. */
export function useStripePage(refresh: () => Promise<unknown>) {
  const { error: showError } = useAlerts()
  const [busy, setBusy] = useState(false)
  const open = async (page: () => Promise<string>) => {
    setBusy(true)
    try {
      window.location.assign(await page())
    } catch (e) {
      showError((e as Error).message)
      await refresh()
      setBusy(false)
    }
  }
  return { busy, open }
}
