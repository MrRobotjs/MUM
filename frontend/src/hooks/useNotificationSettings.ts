import { useCallback, useRef } from 'react'
import useSWR from 'swr'
import { useAuth } from '../contexts/AuthContext'
import { NOTIFICATION_SETTINGS_PATH, fetchNotificationSettings, saveNotificationSettings, withNotificationChange, type NotificationSettingsChange } from '../lib/notificationSettings'

/** The signed-in account's notification settings; a change shows at once and goes back if it can't be saved. */
export function useNotificationSettings(enabled = true) {
  const { user } = useAuth()
  const { data, error, mutate } = useSWR(enabled && user ? [NOTIFICATION_SETTINGS_PATH, user.uuid] : null, ([path]: [string, string]) => fetchNotificationSettings(path))
  // Quick changes are sent one after the other, so the last one is what stays.
  const queue = useRef<Promise<unknown>>(Promise.resolve())
  const change = useCallback(async (next: NotificationSettingsChange) => {
    const saved = queue.current.then(() => saveNotificationSettings(next))
    queue.current = saved.catch(() => undefined)
    await mutate(saved, { optimisticData: (saved, shown) => withNotificationChange((shown ?? saved)!, next), rollbackOnError: true, revalidate: false })
  }, [mutate])
  return { settings: data, error, change, reload: useCallback(() => mutate(), [mutate]) }
}
