import { useEffect, useRef, useState } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpRightFromSquare, faCreditCard, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { ServiceIcon } from '@/components'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { getServiceChipClass } from '../../config/mediaServiceMetadata'
import { useAlerts } from '../../contexts'
import { useAuth } from '../../contexts/AuthContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useOwnSubscription } from '../../hooks/useOwnSubscription'
import { BLOCKED_TEXT, canRetry, checkPayment, checkPaymentChanges, openPaymentsPage, openPayPage, ownAccessText, retryOwnAccess, startPlan, type OfferedPlan, type OwnMembership, type OwnSubscription as OwnSubscriptionPage } from '../../lib/ownSubscription'
import { thenPlan, untilLabel } from '../../lib/planMembers'
import { formatRate, priceEvery, priceText, type PlanPrice } from '../../lib/plans'
import { cn } from '@/lib/utils'
import { MemberStatusBadge } from '../discover/StatusBadges'
import { ConfirmAction, SettingHeader, SettingNotice } from '../users/AccountSettings'
import { Choice } from './Choice'
import { PlanCard } from './PlanCard'

const days = (n: number) => `${n} ${n === 1 ? 'day' : 'days'}`
const EVERY = ['month', 'year'] as const
const EVERY_NAMES = { month: 'monthly', year: 'yearly' } as const

/** Leaves for one of Stripe's pages, which leads back here. */
function useStripePage(refresh: () => Promise<unknown>) {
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

const PayButton = ({ plan, every, busy, onPay, outline = false, className, children }: { plan: { id: number; revision: number }; every: PlanPrice['every']; busy: boolean; outline?: boolean; onPay: (page: () => Promise<string>) => Promise<void>; className?: string; children: React.ReactNode }) => (
  <Button type="button" variant={outline ? 'outline' : 'default'} className={className} disabled={busy} onClick={() => void onPay(() => openPayPage(plan, every))}>{busy ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faCreditCard} />}{children}</Button>
)

/** Looks once for the payment or the changes after someone came back from Stripe, and says when a payment is there. */
function usePaymentCheck(own: OwnSubscriptionPage | undefined, show: (next: OwnSubscriptionPage) => Promise<unknown>) {
  const { success, error: showError } = useAlerts()
  const { refresh: refreshSession } = useAuth()
  const navigate = useNavigate()
  const { payment } = useSearch({ strict: false }) as { payment?: 'done' | 'changed' }
  const looking = own?.payment?.returned === true, waiting = useRef(false)
  useEffect(() => {
    if (!payment) return
    if (payment === 'done') waiting.current = true
    void navigate({ to: '/account', search: { tab: 'subscription' }, replace: true })
    const look = payment === 'done' ? checkPayment : checkPaymentChanges
    look().then(show).catch((e) => showError((e as Error).message))
  }, [payment, navigate, show, showError])
  const paid = own?.member?.by_stripe === true, name = own?.member?.plan.values.name
  useEffect(() => {
    // The payment can be there before they are back, so coming back counts as waiting too.
    if (looking) waiting.current = true
    else if (waiting.current && paid) {
      waiting.current = false
      success(`Thanks! Your ${name} plan is paid.`)
      // The plan can bring new permissions to request.
      void refreshSession()
    }
  }, [looking, paid, name, success, refreshSession])
}

/** Says when something is wrong with the plan, and what to do about it. */
function PlanAlert({ member, until }: { member: OwnMembership; until: string }) {
  const name = member.plan.values.name
  if (member.status !== 'payment_due' && member.status !== 'ended') return null
  const ended = member.status === 'ended', pay = member.pay_every.length > 0, then = thenPlan(member)
  return (
    <Alert variant={ended ? 'destructive' : 'warning'} className="mb-6">
      <FontAwesomeIcon icon={faTriangleExclamation} />
      <AlertTitle>{ended ? `Your ${name} plan has ended` : `Your ${name} plan isn’t paid`}</AlertTitle>
      <AlertDescription>{ended ? pay ? 'Your account, history and requests are still here. Pay for the plan to get it back.' : 'Your account, history and requests are still here. Ask your administrator if you want the plan back.' : <>{member.by_stripe ? `The last payment didn’t go through. Update your card with “Manage payment” before ${until} to keep your access.` : pay ? `Pay for it before ${until} to keep your access.` : `You keep your access until ${until}. Ask your administrator to renew it.`}{then ? ` Otherwise you move to ${then} then.` : ''}</>}</AlertDescription>
    </Alert>
  )
}

/** The plan someone is on, with when it ends. */
function OwnPlan({ member, paying, refresh }: { member: OwnMembership; paying: boolean; refresh: () => Promise<unknown> }) {
  const { busy, open } = useStripePage(refresh)
  const { formatTimestamp } = useAccountDisplay()
  const { values } = member.plan, then = thenPlan(member)
  const until = member.access_ends_at ? formatTimestamp(member.access_ends_at, 'date') : ''
  return (
    <>
      <PlanAlert member={member} until={until} />
      <Card>
        <SettingHeader title={values.name} summary={member.price ? formatRate(member.price) : priceText(values)} action={<MemberStatusBadge status={member.status} />} />
        <CardContent>
          <dl className="grid gap-4 text-sm sm:grid-cols-2">
            <div><dt className="text-muted-foreground">{untilLabel(member)}</dt><dd className="font-medium">{until || 'Never ends'}</dd></div>
            <div><dt className="text-muted-foreground">On this plan since</dt><dd className="font-medium">{formatTimestamp(member.started_at, 'date')}</dd></div>
            {then ? <div><dt className="text-muted-foreground">Then you move to</dt><dd className="font-medium">{then}</dd></div> : null}
          </dl>
          {member.by_stripe || member.pay_every.length && !paying ? (
            <div className="mt-4 space-y-2">
              <div className="flex flex-wrap gap-2">
                {member.by_stripe ? <Button type="button" variant="outline" disabled={busy} onClick={() => void open(openPaymentsPage)}>{busy ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faCreditCard} />}Manage payment</Button> : null}
                {paying ? null : member.pay_every.map((every, i) => {
                  const price = priceEvery(values, every)
                  return price ? <PayButton key={every} plan={member.plan} every={every} busy={busy} onPay={open} outline={member.by_stripe || i > 0}>{member.by_stripe ? `Pay ${EVERY_NAMES[every]} instead` : `Pay ${formatRate(price)}`}</PayButton> : null
                })}
              </div>
              {paying || !member.pay_every.length ? null : <p className="text-xs text-muted-foreground">{member.by_stripe ? `${member.pay_every.map((every) => priceEvery(values, every)).filter((p) => p !== null).map((p) => formatRate(p)).join(' or ')}. It starts right away, and what’s left of the time you paid for is credited to your next payments.` : member.status === 'trial' || member.status === 'active' ? 'You pay by card on Stripe’s page. With more than two days left, the first payment is taken when they run out.' : 'You pay by card on Stripe’s page. It renews by itself until you cancel.'}</p>}
            </div>
          ) : null}
        </CardContent>
      </Card>
    </>
  )
}

/** The servers of someone's plan, with a button to open each. */
function OwnServers({ member, refresh }: { member: OwnMembership; refresh: () => Promise<unknown> }) {
  const { error: showError } = useAlerts()
  const [busy, setBusy] = useState(false)
  const retry = async () => {
    setBusy(true)
    try {
      await retryOwnAccess()
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      setBusy(false)
    }
  }
  return (
    <Card>
      <SettingHeader title={member.status === 'ended' ? 'What you had' : 'What you have'} summary="Servers in your plan"
        action={canRetry(member) ? <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void retry()}>Try again</Button> : null} />
      <CardContent>
        <ul className="divide-y">
          {member.plan.servers.map((server) => {
            const access = member.access.find((a) => a.server_id === server.id)
            const { text, problem } = access ? ownAccessText(member, access) : { text: '', problem: false }
            const waiting = member.working && (access?.state === 'pending' || access?.state === 'working')
            return (
              <li key={server.id} className="flex items-center gap-3 py-3 first:pt-0 last:pb-0">
                <span className={cn('flex size-9 shrink-0 items-center justify-center rounded-full border', getServiceChipClass(server.service_type))}><ServiceIcon serviceType={server.service_type} className="size-4" /></span>
                <div className="min-w-0 flex-1">
                  <p className="font-medium wrap-break-word">{server.server_nickname}</p>
                  <p className="text-sm text-muted-foreground wrap-break-word">{problem ? <FontAwesomeIcon icon={faTriangleExclamation} className="mr-1.5 text-amber-500" /> : null}{text}</p>
                </div>
                {waiting ? <Spinner className="size-4 shrink-0" /> : access?.url && member.status !== 'ended' ? (
                  <Button asChild variant="outline" size="sm"><a href={access.url} target="_blank" rel="noopener noreferrer">Open<FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-3" /></a></Button>
                ) : null}
              </li>
            )
          })}
        </ul>
      </CardContent>
    </Card>
  )
}

/** What happens to the plan someone is on when they start another one that is free or has a free trial. */
function startText(plan: OfferedPlan, member: OwnMembership | null, date: string): string {
  const { name, price, trial_days: free, length_days: length } = plan.values
  const from = member?.status === 'ended' ? null : member
  if (plan.start === 'trial' && price && free) {
    const back = from && !from.plan.values.price && from.plan.values.length_days === null ? `After that you go back to ${from.plan.values.name}` : 'Your access ends after that'
    return `It’s free for ${days(free)}. ${back}, unless you keep the plan for ${priceText(plan.values)}. You get one free trial.`
  }
  const lasts = `It’s free${length ? ` for ${days(length)}` : ' and has no end'}.`
  if (!from) return lasts
  if (plan.starts_at) return `You keep ${from.plan.values.name} until ${date} and move to ${name} then.${from.by_stripe ? ' Stripe takes no more payments.' : ''} ${lasts}`
  return `${name} starts right away. You keep what both plans have and lose the rest of ${from.plan.values.name}.${from.by_stripe ? ` Your payments for ${from.plan.values.name} are cancelled.` : ''} ${lasts}`
}

/** Asks before starting a plan that is free or has a free trial. */
function StartPlan({ plan, member, close, refresh }: { plan: OfferedPlan; member: OwnMembership | null; close: () => void; refresh: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const { refresh: refreshSession } = useAuth()
  const { formatTimestamp } = useAccountDisplay()
  const [busy, setBusy] = useState(false)
  const { name } = plan.values, trial = plan.start === 'trial', changing = member !== null && member.status !== 'ended'
  const date = plan.starts_at ? formatTimestamp(plan.starts_at, 'date') : ''
  const start = async () => {
    setBusy(true)
    try {
      await startPlan(plan)
      success(plan.starts_at ? `You move to ${name} on ${date}.` : `You’re on ${name}. MUM is getting your access ready.`)
      // The plan can bring new permissions to request.
      await refreshSession()
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      close()
    }
  }
  return (
    <ConfirmAction open onOpenChange={(open) => { if (!open) close() }} title={trial ? `Start your free trial of ${name}?` : changing ? `Switch to ${name}?` : `Start ${name}?`} confirmLabel={trial ? 'Start free trial' : changing ? `Switch to ${name}` : 'Start'} busy={busy} onConfirm={() => void start()}>
      <p>{startText(plan, member, date)}</p>
    </ConfirmAction>
  )
}

/** Asks before someone on a plan leaves for Stripe to pay for another one. */
function SwitchPlan({ plan, member, busy, onPay, close }: { plan: OfferedPlan; member: OwnMembership; busy: boolean; onPay: (page: () => Promise<string>) => Promise<void>; close: () => void }) {
  const offered = EVERY.flatMap((every) => priceEvery(plan.values, every) ?? [])
  const [every, setEvery] = useState<PlanPrice['every']>(member.price && offered.some((p) => p.every === member.price?.every) ? member.price.every : offered[0]?.every ?? 'month')
  const { name } = plan.values, from = member.plan.values.name
  return (
    <ConfirmAction open onOpenChange={(open) => { if (!open) close() }} title={`Switch to ${name}?`} confirmLabel="Continue to Stripe" busy={busy} onConfirm={() => void onPay(() => openPayPage(plan, every)).then(close)}>
      <div className="space-y-4">
        {offered.length > 1 ? <Choice<PlanPrice['every']> label="Pay" value={every} options={offered.map((p) => [p.every, formatRate(p)] as const)} onChange={setEvery} /> : null}
        <p>You pay by card on Stripe’s page, and {name} starts right away. You keep what both plans have and lose the rest of {from}.</p>
        {member.by_stripe ? <p>Your payments for {from} stop then{member.status === 'payment_due' ? '' : ', and what’s left of the time you paid for is credited to your next payments'}.</p> : member.status === 'trial' ? <p>Your free trial of {from} ends then.</p> : null}
      </div>
    </ConfirmAction>
  )
}

/** The button or the reason under a plan someone isn't on. */
function PlanAction({ plan, member, busy, onPay, choose }: { plan: OfferedPlan; member: OwnMembership | null; busy: boolean; onPay: (page: () => Promise<string>) => Promise<void>; choose: () => void }) {
  const { formatTimestamp } = useAccountDisplay()
  const { name } = plan.values
  if (plan.blocked) {
    const why = plan.blocked === 'next' && plan.starts_at ? `You move to this plan on ${formatTimestamp(plan.starts_at, 'date')}.` : BLOCKED_TEXT[plan.blocked]
    return why ? <p className="text-sm text-muted-foreground">{why}</p> : null
  }
  const changing = member !== null && member.status !== 'ended'
  if (plan.start !== 'pay' || changing) return <Button type="button" className="w-full" disabled={busy} onClick={choose}>{plan.start === 'trial' ? 'Start free trial' : `${changing ? 'Switch to' : 'Choose'} ${name}`}</Button>
  const prices = EVERY.flatMap((every) => priceEvery(plan.values, every) ?? [])
  return (
    <div className="space-y-2">
      {prices.map((price, i) => <PayButton key={price.every} plan={plan} every={price.every} busy={busy} onPay={onPay} outline={i > 0} className="w-full">{prices.length > 1 ? `Pay ${formatRate(price)}` : 'Pay with Stripe'}</PayButton>)}
    </div>
  )
}

/** What to know about all the other plans at once. */
function plansNote(plans: readonly OfferedPlan[]): string | null {
  const blocked = (why: OfferedPlan['blocked']) => plans.some((p) => p.blocked === why)
  if (blocked('not_allowed')) return 'This is what your users see. You already have everything, so you can’t be on a plan.'
  if (blocked('for_life')) return 'You have your plan for life. Ask your administrator if you want to change it.'
  return blocked('on_plan') ? 'Your last plan is still being ended. You can choose another one in a moment.' : null
}

/** The signed-in person's subscription: their plan, its servers and the other plans. */
export function OwnSubscription() {
  const { data, error, isLoading, mutate } = useOwnSubscription()
  const { busy: leaving, open } = useStripePage(mutate)
  usePaymentCheck(data, mutate)
  const [starting, setStarting] = useState<OfferedPlan | null>(null)
  if (error && !data) return <SettingNotice notice={{ text: (error as Error).message, error: true }} busy={isLoading} onRetry={() => void mutate()} />
  if (!data) return <Skeleton className="h-48 w-full" />
  const { member, payment, plans } = data
  const staff = plans.some((p) => p.blocked === 'not_allowed'), note = plansNote(plans)
  const paying = leaving || payment?.returned === true
  return (
    <div className="space-y-6">
      {payment?.returned ? (
        <Alert>
          <Spinner className="size-4" />
          <AlertTitle>Confirming your payment</AlertTitle>
          <AlertDescription>Stripe is telling MUM that you paid for {payment.plan_name}. This takes a few seconds; you can leave this page.</AlertDescription>
        </Alert>
      ) : null}
      {member ? <div className="account-settings-panels"><OwnPlan member={member} paying={payment?.returned === true} refresh={mutate} /><OwnServers member={member} refresh={mutate} /></div> : null}
      {!data.enabled || !member && !plans.length ? <p className="text-sm text-muted-foreground">There are no plans to choose from right now.</p> : null}
      {plans.length ? (
        <section className="space-y-4" aria-label="Plans">
          <div>
            <h3 className="text-lg font-semibold">{member ? 'Other plans' : staff ? 'Plans' : 'Choose a plan'}</h3>
            {note ? <p className="text-sm text-muted-foreground">{note}</p> : null}
          </div>
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {plans.map((plan) => (
              <PlanCard key={plan.id} plan={plan.values} servers={plan.servers}>
                {plan.start || plan.blocked && (plan.blocked === 'next' || BLOCKED_TEXT[plan.blocked]) ? <PlanAction plan={plan} member={member} busy={paying} onPay={open} choose={() => setStarting(plan)} /> : null}
              </PlanCard>
            ))}
          </div>
        </section>
      ) : null}
      {starting?.start === 'pay' && member ? <SwitchPlan plan={starting} member={member} busy={paying} onPay={open} close={() => setStarting(null)} />
        : starting ? <StartPlan plan={starting} member={member} close={() => setStarting(null)} refresh={mutate} /> : null}
    </div>
  )
}
