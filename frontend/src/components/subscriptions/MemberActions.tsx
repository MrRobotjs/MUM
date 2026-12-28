import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBan, faCheck, faEllipsis, faKey, faRightLeft, faRotateRight, faUser, faUserMinus } from '@fortawesome/free-solid-svg-icons'
import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { AddMemberDialog } from './AddMemberDialog'
import { Choice } from './Choice'
import { ConfirmAction } from '../users/AccountSettings'
import { useAlerts } from '../../contexts'
import { useAuth } from '../../contexts/AuthContext'
import { usePlans } from '../../hooks/usePlans'
import { endPlanMember, giveMemberAccess, memberNeeds, removePlanMember, renewPlanMember, type PlanMember } from '../../lib/planMembers'
import { formatRate, priceEvery, type PlanPrice } from '../../lib/plans'
import { appLinks } from '../../router/appLinks'

/** What can be done with a member by those who may change them, for the members list and the user page. */
export function useMemberActions(refresh: () => Promise<unknown>) {
  const { success, error: showError } = useAlerts()
  const [busy, setBusy] = useState(false)
  const run = async (action: () => Promise<unknown>, done: string) => {
    setBusy(true)
    try {
      await action()
      success(done)
      return true
    } catch (e) {
      showError((e as Error).message)
      return false
    } finally {
      await refresh()
      setBusy(false)
    }
  }
  return {
    busy,
    give: (member: PlanMember) => run(() => giveMemberAccess(member), `Giving ${member.name} what is missing.`),
    retake: (member: PlanMember) => run(() => giveMemberAccess(member), `Ending ${member.name}’s access.`),
    renew: (member: PlanMember, every?: PlanPrice['every']) => run(() => renewPlanMember(member, every), member.status === 'ended' ? `${member.name} is on ${member.plan_name} again. MUM is giving them access now.` : `${member.plan_name} was renewed for ${member.name}.`),
    end: (member: PlanMember) => run(() => endPlanMember(member), `Ending ${member.name}’s access.`),
    remove: (member: PlanMember) => run(() => removePlanMember(member), `${member.name} is off ${member.plan_name}.`),
  }
}

/** Says that their payments stop too. Money already paid isn't given back by itself. */
const StopsPaying = ({ member }: { member: PlanMember }) => (member.by_stripe ? <p>MUM cancels their payments at Stripe first. What they already paid isn’t refunded; you can do that in Stripe.</p> : null)

/** Asks before taking someone off their plan. */
const RemoveMember = ({ member, busy, onRemove, close }: { member: PlanMember; busy: boolean; onRemove: (member: PlanMember) => Promise<boolean>; close: () => void }) => (
  <ConfirmAction open onOpenChange={(open) => { if (!open) close() }} title={`Remove ${member.name} from ${member.plan_name}?`} confirmLabel="Remove" destructive busy={busy}
    onConfirm={() => void onRemove(member).then(close)}>
    <p>{member.status === 'ended' ? 'They leave the list of members. Their access on the servers stays as it is now.' : 'They can no longer request what the plan let them request. Their access on the servers stays. To take it too, end their plan instead.'}</p>
    <StopsPaying member={member} />
  </ConfirmAction>
)

/** Payments that Stripe doesn't take are marked as paid by hand. */
const renewLabel = (member: PlanMember) => (member.status === 'payment_due' || member.status === 'trial' ? 'Mark as paid' : 'Renew')

/** Asks before giving someone more time on their plan. */
function RenewMember({ member, busy, onRenew, close }: { member: PlanMember; busy: boolean; onRenew: (member: PlanMember, every?: PlanPrice['every']) => Promise<boolean>; close: () => void }) {
  const plan = usePlans().data?.plans.find((p) => p.id === member.plan_id)
  const year = plan?.price?.every === 'month' ? priceEvery(plan, 'year') : null
  const [chosen, setEvery] = useState(member.price?.every)
  const every = year ? chosen ?? 'month' : undefined
  return (
    <ConfirmAction open onOpenChange={(open) => { if (!open) close() }} title={member.status === 'trial' ? `Mark ${member.plan_name} as paid for ${member.name}?` : `Renew ${member.plan_name} for ${member.name}?`} confirmLabel={renewLabel(member)} busy={busy} onConfirm={() => void onRenew(member, every).then(close)}>
      {plan?.price && year ? <Choice<PlanPrice['every']> label="Paid every" value={every ?? 'month'} options={[['month', formatRate(plan.price)], ['year', formatRate(year)]]} onChange={setEvery} /> : null}
      <p>{member.status === 'ended'
        ? 'Their plan starts again today and they get their access back. Some servers, like Plex, may send them an invitation to accept first.'
        : member.status === 'trial' ? 'Their first paid period starts the day the free trial ends. MUM doesn’t collect the payment.'
        : 'They get the plan for one more period, counted from the day it ends. MUM doesn’t collect the payment.'}</p>
    </ConfirmAction>
  )
}

/** Asks before ending someone's plan and access. */
const EndMember = ({ member, busy, onEnd, close }: { member: PlanMember; busy: boolean; onEnd: (member: PlanMember) => Promise<boolean>; close: () => void }) => (
  <ConfirmAction open onOpenChange={(open) => { if (!open) close() }} title={`End ${member.plan_name} for ${member.name} now?`} confirmLabel="End now" destructive busy={busy} onConfirm={() => void onEnd(member).then(close)}>
    <p>{member.ends_all_access ? 'They lose all their access on the plan’s servers right away.' : 'They lose what the plan gave them right away and keep what they had before.'} Anyone left with nothing on a server is turned off there. Their account and history in MUM stay, and renewing gives the access back. Some servers, like Plex, may ask them to accept an invitation first.</p>
    <StopsPaying member={member} />
  </ConfirmAction>
)

/** What can be done with a member, behind the "⋯" button. */
export function MemberMenu({ member, refresh, onUserPage = false }: { member: PlanMember; refresh: () => Promise<unknown>; onUserPage?: boolean }) {
  const { busy, give, retake, renew, end, remove } = useMemberActions(refresh)
  const { hasPermission } = useAuth()
  const [asking, setAsking] = useState<'renew' | 'change' | 'end' | 'remove' | null>(null)
  const ended = member.status === 'ended', close = () => setAsking(null)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon" aria-label={`More for ${member.name}`} disabled={busy}><FontAwesomeIcon icon={faEllipsis} /></Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {onUserPage || !hasPermission('view_users') ? null : <DropdownMenuItem asChild><Link {...appLinks.user(member.user_uuid)}><FontAwesomeIcon icon={faUser} />Open user page</Link></DropdownMenuItem>}
          {member.status === 'lifetime' || member.by_stripe ? null : <DropdownMenuItem disabled={member.working} onSelect={() => setAsking('renew')}><FontAwesomeIcon icon={member.status === 'payment_due' || member.status === 'trial' ? faCheck : faRotateRight} />{renewLabel(member)}…</DropdownMenuItem>}
          <DropdownMenuItem disabled={member.working} onSelect={() => setAsking('change')}><FontAwesomeIcon icon={faRightLeft} />Change plan…</DropdownMenuItem>
          {ended ? null : <DropdownMenuItem disabled={member.working} onSelect={() => void give(member)}><FontAwesomeIcon icon={faKey} />Give access again</DropdownMenuItem>}
          {ended && memberNeeds(member).length ? <DropdownMenuItem disabled={member.working} onSelect={() => void retake(member)}><FontAwesomeIcon icon={faBan} />Try to end access again</DropdownMenuItem> : null}
          <DropdownMenuSeparator />
          {ended ? null : <DropdownMenuItem variant="destructive" disabled={member.working} onSelect={() => setAsking('end')}><FontAwesomeIcon icon={faBan} />End now…</DropdownMenuItem>}
          <DropdownMenuItem variant="destructive" disabled={member.working} onSelect={() => setAsking('remove')}><FontAwesomeIcon icon={faUserMinus} />Remove from plan…</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {asking === 'renew' ? <RenewMember member={member} busy={busy} onRenew={renew} close={close} /> : null}
      {asking === 'change' ? <AddMemberDialog member={member} close={close} onAdded={refresh} /> : null}
      {asking === 'end' ? <EndMember member={member} busy={busy} onEnd={end} close={close} /> : null}
      {asking === 'remove' ? <RemoveMember member={member} busy={busy} onRemove={remove} close={close} /> : null}
    </>
  )
}
