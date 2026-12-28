import { useState } from 'react'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBoxArchive, faCircleExclamation, faCreditCard, faPenToSquare, faPlus, faRotateLeft, faTicket, faUserPlus, faUsers } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { AddMemberDialog } from '../components/subscriptions/AddMemberDialog'
import { MembersList } from '../components/subscriptions/MembersList'
import { PlanCard } from '../components/subscriptions/PlanCard'
import { SubscriptionsGate } from '../components/subscriptions/SubscriptionsGate'
import { useAlerts } from '../contexts'
import { useAuth } from '../contexts/AuthContext'
import { usePlanMembers } from '../hooks/usePlanMembers'
import { usePlans, usePlanServers } from '../hooks/usePlans'
import { memberTotals, type PlanMember } from '../lib/planMembers'
import { formatPrice, setPlanArchived, type Plan } from '../lib/plans'
import { appLinks, appPaths } from '../router/appLinks'

const GRID = 'grid gap-4 @xl:grid-cols-2 @5xl:grid-cols-3'

/** "3 of 20 places", or how many members a plan without a limit has. */
const placesText = (plan: Plan, members: number) =>
  plan.max_members === null ? `${members} ${members === 1 ? 'member' : 'members'}` : `${members} of ${plan.max_members} ${plan.max_members === 1 ? 'place' : 'places'}`

function Plans() {
  const { data, error, mutate } = usePlans()
  const catalogue = usePlanServers()
  const members = usePlanMembers()
  const { success, error: showError } = useAlerts()
  const { hasPermission } = useAuth()
  const canEdit = hasPermission('edit_plans'), canInvite = hasPermission('create_invites')
  const [busy, setBusy] = useState<number | null>(null)

  const archive = async (plan: Plan, archived: boolean) => {
    setBusy(plan.id)
    try {
      await setPlanArchived(plan, archived)
      success(archived ? `${plan.name} archived.` : `${plan.name} restored.`)
    } catch (err) {
      showError((err as Error).message)
    } finally {
      await mutate()
      setBusy(null)
    }
  }

  const problem = (error as Error | undefined) ?? catalogue.error
  if (problem) {
    return (
      <Alert variant="destructive">
        <FontAwesomeIcon icon={faCircleExclamation} />
        <AlertTitle>Failed to load the plans</AlertTitle>
        <AlertDescription>{problem.message}</AlertDescription>
      </Alert>
    )
  }
  if (!data || catalogue.loading) return <div className="@container"><div className={GRID}>{[0, 1, 2].map((i) => <Skeleton key={i} className="h-72 w-full rounded-xl" />)}</div></div>

  const plans = data.plans.filter((p) => !p.archived_at), archived = data.plans.filter((p) => p.archived_at)
  return (
    <div className="@container space-y-8">
      {plans.length ? (
        <ul className={GRID}>
          {plans.map((plan) => (
            <li key={plan.id} className="min-w-0">
              <PlanCard plan={plan} servers={catalogue.servers} tag={<Badge variant="secondary">{plan.shown ? 'Shown' : 'Hidden'}</Badge>}>
                <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-4">
                  <span className="text-sm text-muted-foreground">{members.data ? placesText(plan, members.data.filter((m) => m.plan_id === plan.id && m.status !== 'ended').length) : null}</span>
                  <div className="flex flex-wrap gap-2">
                    {canEdit ? <Button variant="ghost" size="sm" disabled={busy !== null} aria-label={`Archive ${plan.name}`} onClick={() => void archive(plan, true)}><FontAwesomeIcon icon={faBoxArchive} />Archive</Button> : null}
                    {canEdit ? <Button variant="secondary" size="sm" asChild><Link {...appLinks.plan(plan.id)} aria-label={`Edit ${plan.name}`}><FontAwesomeIcon icon={faPenToSquare} />Edit</Link></Button> : null}
                    {canInvite ? <Button variant="secondary" size="sm" asChild><Link {...appLinks.inviteToPlan(plan.id)} aria-label={`Invite someone to ${plan.name}`}><FontAwesomeIcon icon={faTicket} />Invite someone</Link></Button> : null}
                  </div>
                </div>
              </PlanCard>
            </li>
          ))}
        </ul>
      ) : (
        <Empty className="border border-dashed border-border/60 bg-muted/30 py-10 sm:py-12">
          <EmptyHeader>
            <EmptyMedia variant="icon"><FontAwesomeIcon icon={faCreditCard} /></EmptyMedia>
            <EmptyTitle>No plans yet</EmptyTitle>
            <EmptyDescription>A plan says which servers and libraries people get, what they may request and what it costs.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      )}
      {archived.length ? (
        <section aria-labelledby="archived-plans" className="space-y-4">
          <div>
            <h2 id="archived-plans" className="text-lg font-semibold">Archived</h2>
            <p className="text-sm text-muted-foreground">Nobody new can join these. Members keep them.</p>
          </div>
          <ul className="divide-y rounded-xl border bg-card">
            {archived.map((plan) => (
              <li key={plan.id} className="flex items-center justify-between gap-3 px-4 py-3">
                <span className="min-w-0 truncate font-medium">{plan.name}</span>
                {canEdit ? <Button variant="outline" size="sm" disabled={busy !== null} aria-label={`Restore ${plan.name}`} onClick={() => void archive(plan, false)}><FontAwesomeIcon icon={faRotateLeft} />Restore</Button> : null}
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  )
}

/** How the subscriptions are doing, in four numbers. */
function Totals({ members }: { members: readonly PlanMember[] }) {
  const { members: on, trial, due, income } = memberTotals(members)
  const cards = [['Members', on], ['On a trial', trial], ['Payment due', due], ['Monthly income', income.length ? income.map((p) => formatPrice(p)).join(' + ') : '–']] as const
  return (
    <dl className="grid grid-cols-2 gap-4 lg:grid-cols-4">
      {cards.map(([label, value]) => (
        <Card key={label} className="gap-1 p-4">
          <dt className="text-sm text-muted-foreground">{label}</dt>
          <dd className="text-2xl font-semibold wrap-break-word">{value}</dd>
        </Card>
      ))}
    </dl>
  )
}

function Members() {
  const { data, mutate } = usePlanMembers()
  const [adding, setAdding] = useState(false)
  const canAdd = useAuth().hasPermission('manage_members')
  return (
    <div className="space-y-4">
      {data?.length ? <Totals members={data} /> : null}
      {canAdd ? <div className="flex justify-end"><Button onClick={() => setAdding(true)}><FontAwesomeIcon icon={faUserPlus} />Add member</Button></div> : null}
      <MembersList />
      {adding ? <AddMemberDialog close={() => setAdding(false)} onAdded={() => mutate()} /> : null}
    </div>
  )
}

/** Admin → Subscriptions: who is on a plan, and the plans, each as the card members see. */
export const SubscriptionsPage = () => {
  const { tab = 'members' } = useSearch({ from: '/admin/subscriptions' })
  const navigate = useNavigate()
  const canEdit = useAuth().hasPermission('edit_plans')
  return (
    <div className="space-y-6">
      <PageHeader title="Subscriptions" description="Who is on a plan, what they get and what it costs." />
      <SubscriptionsGate>
        <Tabs value={tab} onValueChange={(next) => void navigate({ to: appPaths.subscriptions, search: { tab: next === 'plans' ? 'plans' : undefined }, replace: true })}>
          <TabsList>
            <TabsTrigger value="members"><FontAwesomeIcon icon={faUsers} />Members</TabsTrigger>
            <TabsTrigger value="plans"><FontAwesomeIcon icon={faCreditCard} />Plans</TabsTrigger>
          </TabsList>
          <TabsContent value="members" className="mt-4"><Members /></TabsContent>
          <TabsContent value="plans" className="mt-4 space-y-4">
            {canEdit ? <div className="flex justify-end"><Button asChild><Link to={appPaths.newPlan}><FontAwesomeIcon icon={faPlus} />Create plan</Link></Button></div> : null}
            <Plans />
          </TabsContent>
        </Tabs>
      </SubscriptionsGate>
    </div>
  )
}

export default SubscriptionsPage
