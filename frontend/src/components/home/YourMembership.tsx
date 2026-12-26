import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import type { OwnMembership } from '../../lib/ownSubscription'
import { thenPlan, untilLabel } from '../../lib/planMembers'
import { formatRate, priceText } from '../../lib/plans'
import { ACCOUNT_PATH } from '../../router/appLinks'
import { MemberStatusBadge } from '../discover/StatusBadges'
import { HomeSection } from './HomeSection'

/** The signed-in person's plan at a glance; the account's Subscription tab has the rest. */
export const YourMembership = ({ member }: { member: OwnMembership }) => {
  const { formatTimestamp } = useAccountDisplay()
  const { values } = member.plan, then = thenPlan(member)
  const facts = [
    [untilLabel(member), member.access_ends_at ? formatTimestamp(member.access_ends_at, 'date') : 'Never ends'],
    ['Price', member.price ? formatRate(member.price) : priceText(values)],
    ['Member since', formatTimestamp(member.started_at, 'date')],
    ...(then ? [['Then you move to', then]] : []),
  ]
  return (
    <HomeSection title="Your membership">
      <Card className="py-0">
        <CardContent className="flex flex-col gap-4 p-4 sm:p-6 md:flex-row md:items-center md:justify-between">
          <div className="flex min-w-0 flex-1 flex-col gap-4 md:flex-row md:items-center md:gap-10">
            <div className="flex min-w-0 items-center gap-3"><span className="min-w-0 text-xl font-semibold wrap-anywhere">{values.name}</span><MemberStatusBadge status={member.status} /></div>
            <dl className="grid grid-cols-2 gap-x-8 gap-y-3 text-sm sm:flex sm:flex-wrap">{facts.map(([label, value]) => <div key={label}><dt className="text-muted-foreground">{label}</dt><dd className="font-medium">{value}</dd></div>)}</dl>
          </div>
          <Button asChild variant="outline" className="w-full md:w-auto"><Link to={ACCOUNT_PATH} search={{ tab: 'subscription' }}>Manage</Link></Button>
        </CardContent>
      </Card>
    </HomeSection>
  )
}
