import { type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../../components'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { appPaths } from '../../router/appLinks'
import { SubscriptionsGate } from './SubscriptionsGate'

/** A plan page's title and way back, while Subscriptions is on. */
export const PlanLayout = ({ title, description, children }: { title: string; description: string; children: ReactNode }) => (
  <div className="space-y-6">
    <Button variant="ghost" size="sm" asChild><Link to={appPaths.subscriptions} search={{ tab: 'plans' }}><FontAwesomeIcon icon={faArrowLeft} />Back to Subscriptions</Link></Button>
    <PageHeader title={title} description={description} />
    <SubscriptionsGate>{children}</SubscriptionsGate>
  </div>
)

export const PlanAlert = ({ title, children }: { title: string; children: ReactNode }) => (
  <Alert variant="destructive">
    <FontAwesomeIcon icon={faCircleExclamation} />
    <AlertTitle>{title}</AlertTitle>
    <AlertDescription>{children}</AlertDescription>
  </Alert>
)

export const PlanLoading = () => <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading plan...</div>
