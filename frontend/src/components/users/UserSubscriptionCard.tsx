import { useState } from 'react'
import { useSWRConfig } from 'swr'
import { AddMemberDialog } from '../subscriptions/AddMemberDialog'
import { MemberAccess } from '../subscriptions/MemberAccess'
import { MemberMenu, useMemberActions } from '../subscriptions/MemberActions'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { usePlanMembers } from '../../hooks/usePlanMembers'
import { useSubscriptionsFeature } from '../../hooks/usePlans'
import { memberNeeds, thenPlan, untilLabel } from '../../lib/planMembers'
import { userLimitsPath } from '../../lib/requestLimits'
import { SettingHeader, SettingNotice } from './AccountSettings'
import { Button } from '../ui/button'
import { Card, CardContent } from '../ui/card'

/** The plan a person is on and what it gave them, on their user page. */
export function UserSubscriptionCard({ target, name }: { target: string; name: string }) {
  const on = useSubscriptionsFeature()
  const { data, error, isLoading, mutate } = usePlanMembers(target, on)
  const { mutate: readAgain } = useSWRConfig()
  // A plan brings its own request limits, shown in the card below.
  const refresh = () => Promise.all([mutate(), readAgain(userLimitsPath(target))])
  const { formatTimestamp } = useAccountDisplay()
  const { busy, give } = useMemberActions(refresh)
  const [adding, setAdding] = useState(false)
  if (!on) return null
  const member = data?.[0]
  const until = !member ? '' : member.access_ends_at === null ? 'for life' : `${member.status === 'payment_due' ? 'payment due, ' : ''}${untilLabel(member).toLowerCase()} ${formatTimestamp(member.access_ends_at, 'date')}`
  const then = member && thenPlan(member)
  const summary = member ? `${member.plan_name} · ${until}${then ? `, then ${then}` : ''}` : data ? 'Not on a plan' : isLoading ? 'Loading…' : 'Unavailable'
  return (
    <Card>
      <SettingHeader title="Subscription" summary={summary}
        info={<p>The plan decides which servers and libraries this person gets and what they may request. Joining only adds what they’re missing. When the plan ends, what it gave is taken back. Removing them from it stops the requests and keeps their access.</p>}
        action={member ? <MemberMenu member={member} refresh={refresh} onUserPage /> : data ? <Button type="button" variant="outline" size="sm" onClick={() => setAdding(true)}>Add to a plan</Button> : null} />
      {member || error ? (
        <CardContent className="space-y-4">
          {member ? <MemberAccess member={member} /> : null}
          {member && memberNeeds(member).length && member.status !== 'ended' ? <Button type="button" variant="outline" size="sm" disabled={busy || member.working} onClick={() => void give(member)}>Give access again</Button> : null}
          <SettingNotice notice={error ? { text: (error as Error).message, error: true } : null} busy={isLoading} onRetry={() => void mutate()} />
        </CardContent>
      ) : null}
      {adding ? <AddMemberDialog person={{ uuid: target, name }} close={() => setAdding(false)} onAdded={refresh} /> : null}
    </Card>
  )
}
