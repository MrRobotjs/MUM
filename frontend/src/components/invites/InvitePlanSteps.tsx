import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCreditCard, faLock, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { useAlerts } from '../../contexts/AlertContext'
import type { InvitationDraft, RedemptionReceipt } from '../../lib/invitationWizard'
import type { InvitedPlan } from '../../lib/invitedPlans'
import { formatRate, priceEvery, type PlanPrice } from '../../lib/plans'
import { Choice } from '../subscriptions/Choice'
import { PlanLibraries } from './IncludedLibraries'
import { PlanCard } from '../subscriptions/PlanCard'

type Every = PlanPrice['every']
const EVERY = ['month', 'year'] as const
const CHECK_AFTER = 3000

function Step({ title, text, children }: { title: string; text: string; children: ReactNode }) {
  return (
    <div className="bg-muted/50 border rounded-lg p-6">
      <div className="flex items-center gap-3 mb-6">
        <div className="w-10 h-10 rounded-full bg-primary/20 flex items-center justify-center shrink-0">
          <FontAwesomeIcon icon={faCreditCard} className="text-primary text-lg" />
        </div>
        <div className="min-w-0">
          <h2 className="text-xl font-semibold text-foreground mb-1 wrap-break-word">{title}</h2>
          <p className="text-sm text-muted-foreground">{text}</p>
        </div>
      </div>
      {children}
    </div>
  )
}

/** The plans of an invite, to pick one. */
export function ChoosePlan({ plans, picked, busy, onPick }: { plans: InvitedPlan[]; picked: number | null; busy: boolean; onPick: (id: number) => void }) {
  return (
    <Step title="Choose a plan" text="Select a server to see what’s included.">
      <div className="grid items-start gap-4 sm:grid-cols-2">
        {plans.map((plan) => {
          const { name, trial_days: free } = plan.values, chosen = plan.id === picked
          return (
            <PlanCard key={plan.id} plan={plan.values} servers={plan.servers} serverRows={<PlanLibraries plan={plan} />} className={chosen ? 'h-auto border-primary' : 'h-auto'} tag={chosen ? <Badge>Chosen</Badge> : undefined}>
              {plan.full && !chosen ? <p className="text-sm text-muted-foreground">Every place on this plan is taken.</p> : (
                <Button type="button" className="w-full" disabled={busy} onClick={() => onPick(plan.id)}>{chosen ? `Continue with ${name}` : free ? 'Start free trial' : `Choose ${name}`}</Button>
              )}
            </PlanCard>
          )
        })}
      </div>
    </Step>
  )
}

/** Pays for the plan at the end. every is set once their place is kept, and can't change after that. */
export function PayForPlan({ plan, every, busy, onPay, onCancel }: { plan: InvitedPlan; every?: Every; busy: boolean; onPay: (every: Every) => void; onCancel?: () => void }) {
  const prices = EVERY.flatMap((e) => priceEvery(plan.values, e) ?? [])
  const [chosen, setChosen] = useState<Every>(every ?? plan.values.price?.every ?? 'month')
  const price = prices.find((p) => p.every === chosen) ?? prices[0]
  return (
    <Step title={`Pay for ${plan.values.name}`} text={onCancel ? 'Your place is kept for about half an hour. Nothing is charged or set up until you pay.' : 'Your access is set up as soon as you’ve paid.'}>
      <div className="space-y-4">
        {prices.length > 1 && !onCancel ? <Choice<Every> label="How often do you want to pay?" value={chosen} options={prices.map((p) => [p.every, formatRate(p)] as const)} onChange={setChosen} /> : null}
        <Button type="button" className="w-full h-12" disabled={busy} onClick={() => onPay(chosen)}>
          {busy ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faCreditCard} />}
          {price ? `Pay ${formatRate(price)}` : 'Pay'}
        </Button>
        <p className="flex items-start justify-center gap-2 text-xs text-muted-foreground"><FontAwesomeIcon icon={faLock} className="mt-0.5" />You pay by card on Stripe’s page. It renews by itself until you cancel.</p>
        {onCancel ? <Button type="button" variant="ghost" className="w-full" disabled={busy} onClick={onCancel}>I don’t want to pay</Button> : null}
      </div>
    </Step>
  )
}

const Waiting = ({ title, children }: { title: string; children: ReactNode }) => (
  <Alert><Spinner className="size-4" /><AlertTitle>{title}</AlertTitle><AlertDescription>{children}</AlertDescription></Alert>
)

/** Follows a sign-up that was sent and is about a payment, until the access is there. returned: they came back from paying. */
export function InvitePayment({ draft, plan, returned, onCompleted, onStartOver }: { draft: InvitationDraft; plan: InvitedPlan; returned: boolean; onCompleted: (receipt: RedemptionReceipt) => void; onStartOver: () => void }) {
  const { error: showError, info } = useAlerts()
  const [receipt, setReceipt] = useState<RedemptionReceipt | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const after = useRef({ onCompleted, onStartOver })
  after.current = { onCompleted, onStartOver }

  const check = useCallback(async () => {
    try {
      const next = await draft.checkPayment()
      setProblem(null)
      setReceipt(next)
      if (next.status === 'completed') after.current.onCompleted(next)
    } catch (e) {
      if ((e as { code?: string }).code !== 'ATTEMPT_NOT_FOUND') {
        setProblem((e as Error).message)
        return
      }
      draft.forget()
      info('You didn’t pay in time, so your place was given back. Nothing was charged.')
      after.current.onStartOver()
    }
  }, [draft, info])

  const status = receipt?.status
  const following = status === undefined || status === 'running' || status === 'awaiting_payment' && returned
  useEffect(() => { void check() }, [check])
  useEffect(() => {
    if (!following) return
    const timer = setInterval(() => void check(), CHECK_AFTER)
    return () => clearInterval(timer)
  }, [following, check])
  // The browser's Back button can bring this page back as it was left.
  useEffect(() => {
    const shown = (e: PageTransitionEvent) => { if (e.persisted) { setBusy(false); void check() } }
    window.addEventListener('pageshow', shown)
    return () => window.removeEventListener('pageshow', shown)
  }, [check])

  const pay = async () => {
    setBusy(true)
    try {
      window.location.assign(await draft.openPayment())
    } catch (e) {
      showError((e as Error).message)
      setBusy(false)
      void check()
    }
  }
  const cancel = async () => {
    setBusy(true)
    try {
      await draft.cancelPayment()
      after.current.onStartOver()
    } catch (e) {
      showError((e as Error).message)
      setBusy(false)
      void check()
    }
  }

  const name = plan.values.name
  if (status === 'awaiting_payment' && !returned) return <PayForPlan plan={plan} every={draft.period} busy={busy} onPay={() => void pay()} onCancel={() => void cancel()} />
  if (status === 'awaiting_payment') return <Waiting title="Confirming your payment">Stripe is telling MUM that you paid for {name}. This takes a few seconds.</Waiting>
  if (status === 'running') return <Waiting title="You’ve paid. Setting up your access">This usually takes a few seconds. If a server isn’t answering, MUM keeps trying and tells your administrator, so you can close this page.</Waiting>
  if (status === 'failed') {
    return <Alert variant="warning"><FontAwesomeIcon icon={faTriangleExclamation} /><AlertTitle>You’ve paid, but your access isn’t ready</AlertTitle><AlertDescription>MUM couldn’t finish setting it up. Your administrator was told and will sort it out. Reference: {receipt?.id}.</AlertDescription></Alert>
  }
  if (status === 'cancelled') {
    return <Alert variant="destructive"><FontAwesomeIcon icon={faTriangleExclamation} /><AlertTitle>Your access couldn’t be set up</AlertTitle><AlertDescription>{receipt?.paid ? 'MUM cancelled your subscription, so nothing more is charged. Your administrator was told to refund what you paid.' : 'Your administrator cancelled this. Nothing was charged.'} Reference: {receipt?.id}.</AlertDescription></Alert>
  }
  if (problem) return <Alert variant="warning"><FontAwesomeIcon icon={faTriangleExclamation} /><AlertTitle>MUM can’t be reached right now</AlertTitle><AlertDescription>{problem}. This page keeps trying.</AlertDescription></Alert>
  return <Waiting title="Checking your sign-up">One moment.</Waiting>
}
