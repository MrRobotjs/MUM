import { type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCreditCard } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { useAuth } from '../../contexts/AuthContext'
import { useSubscriptionsFeature } from '../../hooks/usePlans'
import { appPaths } from '../../router/appLinks'

/** Shows its children only while Subscriptions is on. */
export function SubscriptionsGate({ children }: { children: ReactNode }) {
  const canTurnOn = useAuth().hasPermission('payment_settings')
  if (useSubscriptionsFeature()) return children
  return (
    <Empty className="border border-dashed border-border/60 bg-muted/30 py-10 sm:py-12">
      <EmptyHeader>
        <EmptyMedia variant="icon"><FontAwesomeIcon icon={faCreditCard} /></EmptyMedia>
        <EmptyTitle>Subscriptions is turned off</EmptyTitle>
        <EmptyDescription>{canTurnOn ? 'Turn it on in Settings → Subscriptions to make plans and put people on them.' : 'Someone with Payment Settings can turn it on.'}</EmptyDescription>
      </EmptyHeader>
      {canTurnOn ? <EmptyContent><Button asChild><Link to={appPaths.subscriptionSettings}>Open Settings → Subscriptions</Link></Button></EmptyContent> : null}
    </Empty>
  )
}
