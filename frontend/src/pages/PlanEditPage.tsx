import { useParams } from '@tanstack/react-router'
import { PlanEditor } from '../components/subscriptions/PlanEditor'
import { PlanAlert, PlanLayout, PlanLoading } from '../components/subscriptions/PlanLayout'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { usePlans, usePlanServers } from '../hooks/usePlans'

/** Subscriptions → a plan. */
export function PlanEditPage() {
  const { planId } = useParams({ from: '/admin/subscriptions/plans/$planId' })
  const plans = usePlans()
  const catalogue = usePlanServers()
  const plan = plans.data?.plans.find((p) => String(p.id) === planId)
  useBreadcrumbNames({ plan: plan?.name })
  const error = (plans.error as Error | undefined) ?? catalogue.error
  return (
    <PlanLayout title="Edit plan" description="Choose what people get and what it costs. New request rules apply to members at once. New servers and libraries reach them when you give access again; nothing is taken away.">
      {error ? <PlanAlert title="Failed to load the plan">{error.message}</PlanAlert> : !plans.data || catalogue.loading ? <PlanLoading />
        : !plan ? <PlanAlert title="Plan not found">There is no plan at this address. Go back to Subscriptions to see your plans.</PlanAlert>
          : plan.archived_at ? <PlanAlert title="This plan is archived">Restore it on Subscriptions to change it.</PlanAlert>
            : <PlanEditor key={`${plan.id}-${plan.revision}`} plan={plan} currencies={plans.data.currencies} catalogue={catalogue} onSaved={async () => { await plans.mutate() }} />}
    </PlanLayout>
  )
}

export default PlanEditPage
