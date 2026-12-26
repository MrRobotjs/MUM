import { useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faStripeS } from '@fortawesome/free-brands-svg-icons'
import { faFloppyDisk, faKey, faLinkSlash, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { useAlerts } from '../../contexts'
import { disconnectStripe, fetchStripeSettings, isTestKey, saveStripeSettings, STRIPE_KEY_PERMISSIONS, STRIPE_KEYS_URL, STRIPE_PROBLEM_TEXT, STRIPE_SETTINGS_PATH, stripeKeyProblem, type StripeSettings } from '../../lib/stripeSettings'
import { SwitchRow } from '../common/SwitchRow'
import { ConfirmAction, SettingIcon, SettingNotice } from '../users/AccountSettings'

/** Asks for a key; saving checks it with Stripe first. */
function StripeKeyDialog({ settings, close, onSaved }: { settings: StripeSettings; close: () => void; onSaved: (next: StripeSettings) => void }) {
  const { success, error: showError } = useAlerts()
  const [key, setKey] = useState('')
  const [saving, setSaving] = useState(false)
  const typed = key.trim() !== '', problem = typed ? stripeKeyProblem(key) : null

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (saving || !typed || problem) return
    setSaving(true)
    try {
      onSaved(await saveStripeSettings(settings, { key, testPayments: settings.test_payments }))
      success(isTestKey(key) ? 'Stripe is connected in test mode.' : 'Stripe is connected. People can pay for your plans now.')
      close()
    } catch (e) {
      showError((e as Error).message)
      setSaving(false)
    }
  }

  return (
    <ResponsiveDialog icon={faKey} size="md" open onOpenChange={(open) => { if (!open && !saving) close() }}
      title={settings.connected ? 'Replace the Stripe key' : 'Connect Stripe'}
      description="MUM uses a restricted key, which can only do what you allow it to."
      footer={[
        <Button key="cancel" variant="outline" onClick={close} disabled={saving}>Cancel</Button>,
        <Button key="save" type="submit" form="stripe-key-form" disabled={saving || !typed || problem !== null}>{saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}Save</Button>,
      ]}>
      <form id="stripe-key-form" onSubmit={(e) => void submit(e)} className="space-y-4">
        <ol className="list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
          <li><a href={STRIPE_KEYS_URL} target="_blank" rel="noopener noreferrer" className="text-primary hover:underline">Create a restricted key</a> in your Stripe dashboard.</li>
          <li>Set {STRIPE_KEY_PERMISSIONS.map((name, i) => <span key={name}>{i === 0 ? '' : i === STRIPE_KEY_PERMISSIONS.length - 1 ? ' and ' : ', '}<strong className="text-foreground">{name}</strong></span>)} to Write. Leave the rest on None.</li>
          <li>Paste the key here.</li>
        </ol>
        <div className="space-y-2">
          <Label htmlFor="stripe-key">Restricted key</Label>
          <Input id="stripe-key" type="password" autoComplete="off" maxLength={260} value={key} onChange={(e) => setKey(e.target.value)} placeholder="rk_live_…" aria-invalid={problem !== null} disabled={saving} />
          {problem ? <p className="text-sm text-destructive">{problem}</p> : <p className="text-xs text-muted-foreground">MUM checks it with Stripe before saving and never shows it again. A key in test mode lets you try everything without real money.</p>}
        </div>
      </form>
    </ResponsiveDialog>
  )
}

/** Payments on Settings → Subscriptions: which Stripe account people pay to. */
export function StripeCard() {
  const { success, error: showError } = useAlerts()
  const { data, error, isLoading, mutate } = useSWR(STRIPE_SETTINGS_PATH, fetchStripeSettings)
  const [asking, setAsking] = useState<'key' | 'disconnect' | null>(null)
  const [busy, setBusy] = useState(false)
  if (!data) return error ? <SettingNotice notice={{ text: (error as Error).message, error: true }} busy={isLoading} onRetry={() => void mutate()} /> : <Skeleton className="h-48 w-full rounded-xl" />
  const show = (next: StripeSettings) => void mutate(next, { revalidate: false })
  const run = async (change: Promise<StripeSettings>, done: string) => {
    setBusy(true)
    try {
      show(await change)
      success(done)
    } catch (e) {
      showError((e as Error).message)
      await mutate()
    } finally {
      setBusy(false)
      setAsking(null)
    }
  }
  const { connected, live, paying } = data
  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-center gap-3">
          <SettingIcon className="bg-indigo-500/10 text-indigo-500"><FontAwesomeIcon icon={faStripeS} /></SettingIcon>
          <div className="min-w-0 flex-1">
            <CardTitle className="mb-1 flex flex-wrap items-center gap-2 text-lg font-semibold">Payments with Stripe{connected && !live ? <Badge variant="outline">Test mode</Badge> : null}</CardTitle>
            <CardDescription>{!connected ? 'Not connected' : paying ? `${paying} ${paying === 1 ? 'person pays' : 'people pay'} through Stripe` : 'Connected'}</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {data.problem ? (
          <Alert variant="warning">
            <FontAwesomeIcon icon={faTriangleExclamation} />
            <AlertTitle>Nobody can pay right now</AlertTitle>
            <AlertDescription>{STRIPE_PROBLEM_TEXT[data.problem]} Members keep their access meanwhile.</AlertDescription>
          </Alert>
        ) : null}
        <p className="text-sm text-muted-foreground">People pay by card on Stripe’s own page, and MUM renews or ends their plan to match. The money goes to your Stripe account and MUM never sees a card. Without Stripe, you mark payments as paid yourself.</p>
        {connected && !live ? <SwitchRow id="stripe-test-payments" label="Allow test payments" hint="Stripe’s test cards work without real money, so anyone who knows one gets the plan. Turn it on only while you try things out." checked={data.test_payments} disabled={busy} onChange={(on) => void run(saveStripeSettings(data, { testPayments: on }), on ? 'People can use test cards now.' : 'Test cards are off.')} /> : null}
        {connected && !data.service_sign_in ? <p className="text-sm text-muted-foreground">People who join through an invite need media server sign-in to open MUM and pay. It’s off in General settings.</p> : null}
        <p className="text-xs text-muted-foreground">Only charge for what you have the rights to share. You’re responsible for taxes and refunds, which you handle in Stripe.</p>
        <div className="flex flex-wrap gap-2">
          <Button type="button" size="sm" disabled={busy} onClick={() => setAsking('key')}><FontAwesomeIcon icon={faKey} />{connected ? 'Replace key' : 'Connect Stripe'}</Button>
          {connected ? <Button type="button" size="sm" variant="ghost" className="text-destructive" disabled={busy} onClick={() => setAsking('disconnect')}><FontAwesomeIcon icon={faLinkSlash} />Disconnect</Button> : null}
        </div>
      </CardContent>
      {asking === 'key' ? <StripeKeyDialog settings={data} close={() => setAsking(null)} onSaved={show} /> : null}
      <ConfirmAction open={asking === 'disconnect'} onOpenChange={(open) => { if (!open) setAsking(null) }} title="Disconnect Stripe?" confirmLabel="Disconnect" destructive busy={busy} onConfirm={() => void run(disconnectStripe(data), 'Stripe is disconnected.')}>
        <p>{paying ? 'People still pay through Stripe. End or remove them from their plans first, so nobody keeps being charged.' : 'MUM forgets the key and nobody can pay through Stripe any more. Your Stripe account stays as it is.'}</p>
      </ConfirmAction>
    </Card>
  )
}
