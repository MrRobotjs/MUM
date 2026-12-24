import type { ReactNode } from 'react'
import { Navigate, useParams } from '@tanstack/react-router'
import { useAuth } from '../../contexts/AuthContext'
import { useArrApps } from '../../hooks/useArrApps'
import { arrAppSlug, findArrApp, type ArrApp } from '../../lib/arrApps'
import { HOME_PATH } from '../../router/routePaths'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'

/** Finds the Arr app a page's address names, for administrators only. */
export const ArrAppFrame = ({ children }: { children: (app: ArrApp, slug: string) => ReactNode }) => {
  const { isAdministrator } = useAuth()
  const { appId } = useParams({ strict: false }) as { appId?: string }
  const { apps, loading, error } = useArrApps(isAdministrator)
  if (!isAdministrator) return <Navigate to={HOME_PATH} replace />
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading) return <Skeleton className="h-28 w-full rounded-xl" />
  const app = appId ? findArrApp(apps, appId) : undefined
  if (!app) return <Alert><AlertDescription>This Arr app wasn't found. It may have been renamed or removed.</AlertDescription></Alert>
  return <div key={app.id} className="space-y-6">{children(app, arrAppSlug(apps, app))}</div>
}

export default ArrAppFrame
