import { useState } from 'react'
import { useSWRConfig } from 'swr'
import { SwitchRow } from '../common/SwitchRow'
import { AddMemberDialog } from '../subscriptions/AddMemberDialog'
import { MemberAccess } from '../subscriptions/MemberAccess'
import { MemberMenu, useMemberActions } from '../subscriptions/MemberActions'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useUserSubscription } from '../../hooks/usePlanMembers'
import { useSubscriptionsFeature } from '../../hooks/usePlans'
import { memberNeeds, showSubscriptions, shownMessage, thenPlan, untilLabel } from '../../lib/planMembers'
import { userLimitsPath } from '../../lib/requestLimits'
import { SettingHeader, SettingNotice } from './AccountSettings'
import { Button } from '../ui/button'
import { Card, CardContent } from '../ui/card'

/** The plan a person is on and what it gave them, on their user page. */
export function UserSubscriptionCard({ target, name, administrator }: { target: string; name: string; administrator: boolean }) {
  const on = useSubscriptionsFeature()
  const { hasPermission } = useAuth()
  const { data, error, isLoading, mutate } = useUserSubscription(target, on)
  const { mutate: readAgain } = useSWRConfig()
  // A plan brings its own request limits, shown in the card below.
  const refresh = () => Promise.all([mutate(), readAgain(userLimitsPath(target))])
  const { formatTimestamp } = useAccountDisplay()
  const { busy, give } = useMemberActions(refresh)
  const [adding, setAdding] = useState(false)
  const { success, error: showError } = useAlerts()
  const [switching, setSwitching] = useState(false)
  if (!on) return null
  const member = data?.member ?? undefined
  const canManage = data?.can_manage === true
  const onPlan = member !== undefined && member.status !== 'ended'
  const show = async (shown: boolean) => {
    setSwitching(true)
    try {
      const change = await showSubscriptions([target], shown)
      if (change.kept.length) showError(shownMessage(change, shown))
      else success(shown ? `${name} sees subscriptions now.` : `Subscriptions are hidden from ${name}.`)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await mutate()
      setSwitching(false)
    }
  }
  const until = !member ? '' : member.access_ends_at === null ? 'for life' : `${member.status === 'payment_due' ? 'payment due, ' : ''}${untilLabel(member).toLowerCase()} ${formatTimestamp(member.access_ends_at, 'date')}`
  const then = member && thenPlan(member)
  const summary = member ? `${member.plan_name} · ${until}${then ? `, then ${then}` : ''}` : data ? 'Not on a plan' : isLoading ? 'Loading…' : 'Unavailable'
  return (
    <Card>
      <SettingHeader title="Subscription" summary={summary}
        info={<p>The plan decides which servers and libraries this person gets and what they may request. Joining only adds what they’re missing. When the plan ends, what it gave is taken back. Removing them from it stops the requests and keeps their access. Hide subscriptions from people whose access you manage yourself.</p>}
        action={!canManage ? null : member ? <MemberMenu member={member} refresh={refresh} onUserPage /> : <Button type="button" variant="outline" size="sm" onClick={() => setAdding(true)}>Add to a plan</Button>} />
      {data || error ? (
        <CardContent className="space-y-4">
          {member ? <MemberAccess member={member} /> : null}
          {data && !canManage && hasPermission('manage_members') ? <p className="text-sm text-muted-foreground">You can only change the plan of people whose highest role is below yours.</p> : null}
          {canManage && member && memberNeeds(member).length && member.status !== 'ended' ? <Button type="button" variant="outline" size="sm" disabled={busy || member.working} onClick={() => void give(member)}>Give access again</Button> : null}
          {data ? <SwitchRow id={`subscriptions-shown-${target}`} label="Show them subscriptions" checked={data.shown} onChange={(shown) => void show(shown)} disabled={!canManage || switching || (data.shown && (onPlan || administrator))}
            hint={administrator ? 'Administrators always see them.' : onPlan ? 'They’re on a plan. End it first to hide subscriptions.' : data.shown ? 'They see the plans you offer and can start one.' : 'They see no plans or prices and are never asked to pay. You manage their access yourself.'} /> : null}
          <SettingNotice notice={error ? { text: (error as Error).message, error: true } : null} busy={isLoading} onRetry={() => void mutate()} />
        </CardContent>
      ) : null}
      {adding ? <AddMemberDialog person={{ uuid: target, name }} close={() => setAdding(false)} onAdded={refresh} /> : null}
    </Card>
  )
}
