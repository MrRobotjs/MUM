import { useCallback, useMemo, useState } from 'react'
import { faRightLeft, faUserPlus } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Choice } from './Choice'
import { SwitchRow } from '../common/SwitchRow'
import { MUMAccountPicker } from '../users/MUMAccountPicker'
import { useAlerts } from '../../contexts'
import { usePlans } from '../../hooks/usePlans'
import type { MUMAccountOption } from '../../lib/mumAccounts'
import { addPlanMember, changeMemberPlan, type PlanMember } from '../../lib/planMembers'
import { formatRate, priceEvery, priceText, type Plan, type PlanPrice } from '../../lib/plans'

const NOBODY: readonly string[] = []

/** How long someone put on the plan by hand has it. */
const lasts = (plan: Plan, forLife: boolean, trial: boolean, every: PlanPrice['every'] | undefined) =>
  trial ? `It’s free for ${plan.trial_days} ${plan.trial_days === 1 ? 'day' : 'days'}. Their access ends after that, unless you mark it as paid.` :
  forLife || (!plan.price && plan.length_days === null) ? 'They keep it for life.'
    : plan.price ? `They have it for one ${every ?? plan.price.every} from today. MUM doesn’t collect the payment.`
      : `They have it for ${plan.length_days} ${plan.length_days === 1 ? 'day' : 'days'} from today.`

/** Puts a person on a plan, or moves a member to another one. Without a person it asks for one; members are already on a plan and aren't offered. */
export function AddMemberDialog({ person, member, members = NOBODY, close, onAdded }: { person?: { uuid: string; name: string }; member?: PlanMember; members?: readonly string[]; close: () => void; onAdded: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const { data, error } = usePlans()
  const plans = useMemo(() => (data?.plans ?? []).filter((p) => !p.archived_at && p.id !== member?.plan_id), [data, member])
  const [chosen, setChosen] = useState<MUMAccountOption | null>(null)
  const [planId, setPlanId] = useState('')
  const [forLife, setForLife] = useState(false)
  const [trial, setTrial] = useState(false)
  const [yearly, setYearly] = useState(false)
  const [endsAll, setEndsAll] = useState(false)
  const [busy, setBusy] = useState(false)
  const offered = useCallback((a: MUMAccountOption) => a.userType !== 'owner' && !members.includes(a.uuid), [members])
  const who = member ? { uuid: member.user_uuid, name: member.name } : person ?? (chosen ? { uuid: chosen.uuid, name: chosen.displayName } : null)
  const plan = plans.find((p) => String(p.id) === planId)
  const year = plan?.price?.every === 'month' ? priceEvery(plan, 'year') : null
  const every: PlanPrice['every'] | undefined = year ? (yearly ? 'year' : 'month') : undefined
  const inTrial = trial && plan?.trial_days != null
  const ends = plan !== undefined && (plan.price !== null || plan.length_days !== null)

  const add = async () => {
    if (!who || !plan || busy) return
    setBusy(true)
    try {
      const how = { forLife: ends && forLife && !inTrial, trial: inTrial, every: inTrial || forLife ? undefined : every }
      if (member) await changeMemberPlan(member, plan, how)
      else await addPlanMember(who.uuid, plan, { ...how, endsAll })
      success(`${who.name} is on ${plan.name}. MUM is ${member ? 'changing their access' : 'giving them access'} now.`)
      await onAdded()
      close()
    } catch (e) {
      showError((e as Error).message)
      if (!member) return setBusy(false)
      // Their payments can have changed them, so start from how they are now.
      await onAdded()
      close()
    }
  }

  return (
    <ResponsiveDialog open icon={member ? faRightLeft : faUserPlus} onOpenChange={(open) => { if (!open && !busy) close() }} title={member ? `Change ${member.name}’s plan` : person ? `Add ${person.name} to a plan` : 'Add member'}
      description={member ? `They get what the new plan has and they’re missing, then lose what only ${member.plan_name} gave.` : 'They get what the plan has and they’re missing. Nothing they have is taken away.'}
      footer={
        <>
          <Button variant="outline" disabled={busy} onClick={close}>Cancel</Button>
          <Button disabled={busy || !who || !plan} onClick={() => void add()}>{busy ? <Spinner className="size-4" /> : null}{member ? 'Change plan' : 'Add to plan'}</Button>
        </>
      }>
      <div className="space-y-5">
        {person || member ? null : <MUMAccountPicker id="plan-member" offered={offered} selected={chosen} onSelect={setChosen} />}
        <div className="space-y-2">
          <Label htmlFor="plan-member-plan">Plan</Label>
          {error ? <p className="text-sm text-destructive">{(error as Error).message}</p> : data && !plans.length ? <p className="text-sm text-muted-foreground">{member ? 'There is no other plan. Create one first.' : 'There are no plans yet. Create one first.'}</p> : (
            <Select value={planId} onValueChange={setPlanId} disabled={busy || !data}>
              <SelectTrigger id="plan-member-plan" className="w-full"><SelectValue placeholder="Choose a plan" /></SelectTrigger>
              <SelectContent>{plans.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name} · {priceText(p)}</SelectItem>)}</SelectContent>
            </Select>
          )}
          {plan ? <p className="text-xs text-muted-foreground">{lasts(plan, forLife, inTrial, every)}</p> : null}
        </div>
        {plan?.price && year && !inTrial && !forLife ? <Choice<PlanPrice['every']> label="Paid every" value={every ?? 'month'} options={[['month', formatRate(plan.price)], ['year', formatRate(year)]]} onChange={(v) => setYearly(v === 'year')} /> : null}
        {plan?.trial_days ? <SwitchRow id="plan-member-trial" label="Start with the free trial" hint="Each person gets one free trial. It has no grace period." checked={trial} onChange={setTrial} /> : null}
        {ends && !inTrial ? <SwitchRow id="plan-member-life" label="For life" hint="They keep the plan without an end." checked={forLife} onChange={setForLife} /> : null}
        {plan && !member ? <SwitchRow id="plan-member-ends-all" label="End all their access with the plan" hint="When the plan ends, they lose everything they have on its servers. Otherwise they keep what they had before." checked={endsAll} onChange={setEndsAll} /> : null}
        {member?.by_stripe ? <p className="text-sm text-muted-foreground">MUM cancels their payments at Stripe first. What they already paid isn’t refunded; you can do that in Stripe. They can pay for the new plan on their Subscription page.</p> : null}
      </div>
    </ResponsiveDialog>
  )
}
