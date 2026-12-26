import { useState } from 'react'
import useSWR from 'swr'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faCreditCard } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { useAlerts } from '../contexts'
import { useAuth } from '../contexts/AuthContext'
import { StripeCard } from '../components/subscriptions/StripeCard'
import { SwitchRow } from '../components/common/SwitchRow'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { fetchSubscriptionSettings, GRACE_DAYS_MAX, saveSubscriptionSettings, SUBSCRIPTION_SETTINGS_PATH, validGraceDays, type SubscriptionChoices, type SubscriptionSettings } from '../lib/subscriptionSettings'
import { appPaths } from '../router/appLinks'

function SubscriptionSettingsFields({ saved, refresh }: { saved: SubscriptionSettings; refresh: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const { refresh: refreshSession } = useAuth()
  const [form, setForm] = useState<SubscriptionChoices>(saved)
  const [saving, setSaving] = useState(false)
  const { enabled } = form
  const change = (next: Partial<SubscriptionChoices>) => setForm({ ...form, ...next })
  const graceOk = validGraceDays(form.grace_days)
  const dirty = enabled !== saved.enabled || !Object.is(form.grace_days, saved.grace_days) || form.remove_from_plex !== saved.remove_from_plex

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!dirty || saving) return
    if (!graceOk) return showError(`The grace period is 0 to ${GRACE_DAYS_MAX} days.`)
    setSaving(true)
    try {
      await saveSubscriptionSettings(form, saved.revision)
      await Promise.all([refresh(), refreshSession()])
      success(enabled === saved.enabled ? 'Subscription settings saved.' : enabled ? 'Subscriptions turned on.' : 'Subscriptions turned off.')
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form id="subscription-settings-form" onSubmit={(e) => void submit(e)} className="space-y-6">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20"><FontAwesomeIcon icon={faCreditCard} className="size-5 text-primary" /></div>
            <div className="min-w-0 flex-1">
              <CardTitle className="mb-1 text-xl font-semibold">Subscriptions</CardTitle>
              <CardDescription>Plans with the servers, libraries and requests people can have</CardDescription>
            </div>
            {saved.enabled ? <Button type="button" variant="outline" size="sm" className="basis-full sm:basis-auto" asChild><Link to={appPaths.subscriptions}>Open Subscriptions</Link></Button> : null}
          </div>
        </CardHeader>
        <CardContent className="space-y-2">
          <div className="flex items-center gap-3">
            <Switch id="subscriptions-enabled" checked={enabled} disabled={saving} onCheckedChange={(on) => change({ enabled: on === true })} />
            <Label htmlFor="subscriptions-enabled" className="cursor-pointer font-normal">Turn on Subscriptions</Label>
          </div>
          <p className="text-xs text-muted-foreground">Adds Subscriptions to the Admin sidebar, where you make plans and put people on them. Off, Subscriptions is hidden, nobody can join a plan and no plan ends. Members keep what their plan gives them.</p>
        </CardContent>
      </Card>
      {enabled ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-lg font-semibold">When a plan ends</CardTitle>
            <CardDescription>MUM takes back what the plan gave by itself. What people had before they joined stays, unless you chose otherwise when you added them.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-6">
            <div className="space-y-2">
              <Label htmlFor="subscriptions-grace">Grace period after a missed payment</Label>
              <div className="flex items-center gap-2">
                <Input id="subscriptions-grace" type="number" inputMode="numeric" min={0} max={GRACE_DAYS_MAX} step={1} className="w-24" disabled={saving} aria-invalid={!graceOk}
                  value={Number.isNaN(form.grace_days) ? '' : form.grace_days} onChange={(e) => change({ grace_days: e.target.valueAsNumber })} />
                <span className="text-sm text-muted-foreground">days</span>
              </div>
              <p className="text-xs text-muted-foreground">They’re told at once and keep everything until it’s over. 0 ends their access right away. Plans without a price have none.</p>
            </div>
            <SwitchRow id="subscriptions-plex" label="Remove from Plex" hint="Plex allows about 100 people, so this frees their place once they have nothing left there. They need a new invitation to come back. Off, MUM only stops sharing the server." checked={form.remove_from_plex} disabled={saving} onChange={(on) => change({ remove_from_plex: on })} />
          </CardContent>
        </Card>
      ) : null}
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(saved)} formId="subscription-settings-form" />
    </form>
  )
}

/** Settings → Subscriptions: whether MUM offers plans, and what happens when one ends. */
export const AdminSettingsSubscriptionsPage = () => {
  const { data, error, mutate } = useSWR(SUBSCRIPTION_SETTINGS_PATH, fetchSubscriptionSettings)
  return (
    <div className="space-y-6">
      <PageHeader title="Subscriptions" description="Whether you offer plans to people, and what happens when one ends." />
      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} />
          <AlertTitle>Failed to load the subscription settings</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : !data ? (
        <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading subscription settings...</div>
      ) : (
        <>
          <SubscriptionSettingsFields key={data.revision} saved={data} refresh={() => mutate()} />
          {data.enabled ? <StripeCard /> : null}
        </>
      )}
    </div>
  )
}

export default AdminSettingsSubscriptionsPage
