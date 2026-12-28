import { useState } from 'react'
import useSWR from 'swr'
import { Card, CardContent } from '../ui/card'
import { Button } from '../ui/button'
import { Label } from '../ui/label'
import { Switch } from '../ui/switch'
import { SettingHeader } from './AccountSettings'
import { useAuth } from '../../contexts/AuthContext'
import { useAlerts } from '../../contexts/AlertContext'
import { REQUEST_NOTIFICATIONS_PATH, fetchRequestNotifications, saveRequestNotifications } from '../../lib/requestNotifications'

/** One switch for request and issue notifications; it saves when turned. */
export function RequestNotificationsCard() {
  const { user, hasAdminAccess } = useAuth()
  const { success, error: showError } = useAlerts()
  const { data, error, isLoading, mutate } = useSWR(user ? [REQUEST_NOTIFICATIONS_PATH, user.uuid] : null, ([path]: [string, string]) => fetchRequestNotifications(path))
  const [busy, setBusy] = useState(false)

  const change = async (enabled: boolean) => {
    if (busy) return
    setBusy(true)
    try {
      await mutate(await saveRequestNotifications(enabled), { revalidate: false })
      success(enabled ? 'Request and issue notifications turned on.' : 'Request and issue notifications turned off.')
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card>
      <SettingHeader title="Requests and issues" info={<>
        <p>MUM tells you when a request you made or joined is approved, declined or ready to watch, and when something changes on an issue you reported or follow.</p>
        {hasAdminAccess ? <p>As an administrator you also hear when someone makes a request when sending one to an Arr app fails, and when someone reports or answers an issue.</p> : null}
      </>} />
      <CardContent className="space-y-3">
        <div className="account-preference-row flex items-start justify-between gap-4">
          <Label htmlFor="request-notifications">Request and issue notifications</Label>
          <Switch id="request-notifications" checked={data ?? false} onCheckedChange={(value) => void change(value)} disabled={busy || isLoading || data === undefined} />
        </div>
        {error ? (
          <div className="flex flex-wrap items-center gap-3">
            <p className="text-sm text-destructive">Couldn’t read this setting.</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void mutate()}>Refresh</Button>
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
