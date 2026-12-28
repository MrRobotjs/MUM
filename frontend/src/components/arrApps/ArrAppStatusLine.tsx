import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { fetchIntegrationHealth, useDashboardData } from '../../lib/dashboard'
import { ARR_APPS, ARR_HEALTH, type ArrApp } from '../../lib/arrApps'
import { cn } from '@/lib/utils'

/** An Arr app's type, its last health check and its version: "Sonarr · ● Connected · v4.0.20". */
export const ArrAppStatusLine = ({ app, className }: { app: ArrApp; className?: string }) => {
  const { data: healthRows } = useDashboardData('dashboard:integration-health', () => fetchIntegrationHealth(), 30_000, 'view_arr_apps')
  const { formatTimestamp } = useAccountDisplay()
  const health = healthRows?.find((row) => row.id === app.id)
  const status = ARR_HEALTH[health?.status ?? 'unchecked']
  return (
    <p className={cn('flex flex-wrap items-center gap-x-2 gap-y-1 text-sm', className)}>
      <span>{ARR_APPS[app.kind].name}</span>
      <span aria-hidden="true">·</span>
      <span className={cn('inline-flex items-center gap-1.5', status.className)} title={health?.checked_at ? `Last checked ${formatTimestamp(health.checked_at)}` : undefined}>
        <span aria-hidden="true" className="size-2 rounded-full bg-current" />{status.label}
      </span>
      {app.version ? <><span aria-hidden="true">·</span><span>v{app.version}</span></> : null}
    </p>
  )
}

export default ArrAppStatusLine
