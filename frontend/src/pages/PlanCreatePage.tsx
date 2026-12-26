import { useEffect, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { PlanEditor } from '../components/subscriptions/PlanEditor'
import { PlanAlert, PlanLayout, PlanLoading } from '../components/subscriptions/PlanLayout'
import { usePlans, usePlanServers } from '../hooks/usePlans'
import { appPaths } from '../router/appLinks'

/** Subscriptions → Create plan. */
export function PlanCreatePage() {
  const navigate = useNavigate()
  const plans = usePlans()
  const catalogue = usePlanServers()
  const [created, setCreated] = useState(false)
  const error = (plans.error as Error | undefined) ?? catalogue.error
  useEffect(() => {
    if (created) void navigate({ to: appPaths.subscriptions, search: { tab: 'plans' } })
  }, [created, navigate])
  return (
    <PlanLayout title="Create plan" description="Choose what people get and what it costs. Nobody is on it until you add them.">
      {error ? <PlanAlert title="Failed to load">{error.message}</PlanAlert> : !plans.data || catalogue.loading ? <PlanLoading /> : (
        <PlanEditor currencies={plans.data.currencies} catalogue={catalogue} onSaved={async () => { await plans.mutate(); setCreated(true) }} />
      )}
    </PlanLayout>
  )
}

export default PlanCreatePage
