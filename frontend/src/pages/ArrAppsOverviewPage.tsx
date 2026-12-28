import { Link, Navigate } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faPlus } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ArrAppOverviewCard } from '../components/arrApps/ArrAppOverviewCard'
import { ArrAppsLibraryHealth } from '../components/arrApps/ArrAppsLibraryHealth'
import { ARR_LOOK, ArrMark } from '../components/arrApps/ArrMark'
import { useAuth } from '../contexts/AuthContext'
import { useArrApps } from '../hooks/useArrApps'
import { useArrAppsOverview } from '../hooks/useArrAppsOverview'
import { arrAppSlugById } from '../lib/arrApps'
import { overviewHeadline, shortSpan } from '../lib/arrAppsOverview'
import { PASS_ICONS, PASS_NAMES, PASS_TINTS } from '../lib/keepSearching'
import { appLinks } from '../router/appLinks'
import { HOME_PATH } from '../router/routePaths'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

/**
 * Arr Apps → Overview: Keep searching over every Arr app,
 * with library health, the latest searches and a card per app. It reads
 * MUM's own records, so opening it asks nothing of the apps.
 */
export const ArrAppsOverviewPage = () => {
  const { hasPermission } = useAuth()
  const canView = hasPermission('view_arr_apps')
  const canEdit = hasPermission('edit_arr_apps')
  const { overview, error, refresh } = useArrAppsOverview()
  const { apps } = useArrApps(canView)
  if (!canView) return <Navigate to={HOME_PATH} replace />
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (!overview) return <Skeleton className="h-64 w-full rounded-xl" />
  // Times are counted from when the overview was read, so they move with each refresh.
  const now = Date.parse(overview.checked_at)

  return (
    <div className="space-y-6">
      <PageHeader title="Overview" description={overviewHeadline(overview, now)} />

      <ArrAppsLibraryHealth library={overview.library} />

      <Card>
        <CardContent className="space-y-3">
          <h2 className="text-xs tracking-wide text-emerald-600 uppercase dark:text-emerald-400">Recent searches</h2>
          {overview.recent.length ? (
            <ul className="divide-y border-t">
              {overview.recent.map((r, i) => (
                <li key={i} className="flex items-center gap-3 py-2.5 text-sm last:pb-0">
                  <FontAwesomeIcon icon={PASS_ICONS[r.pass]} className={cn('text-xs', PASS_TINTS[r.pass])} title={PASS_NAMES[r.pass]} />
                  <span className="min-w-0 flex-1 truncate">{r.title}</span>
                  <span className={cn('inline-flex shrink-0 items-center gap-1.5 text-xs font-medium tracking-wide uppercase', ARR_LOOK[r.app_type].text)}>
                    <ArrMark kind={r.app_type} className="size-3.5" />{r.app_name}{r.is_4k ? ' · 4K' : ''}
                  </span>
                  <span className="w-16 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{shortSpan(now - Date.parse(r.searched_at))} ago</span>
                </li>
              ))}
            </ul>
          ) : <p className="text-sm text-muted-foreground">Nothing searched yet.</p>}
        </CardContent>
      </Card>

      <section className="space-y-4">
        <div className="flex items-center gap-4">
          <h2 className="text-lg font-semibold">Apps</h2>
          <div className="h-px flex-1 bg-border" />
          {canEdit && <Button variant="outline" size="sm" asChild><Link {...appLinks.arrAppsSettings()}><FontAwesomeIcon icon={faPlus} />Add app</Link></Button>}
        </div>
        {overview.apps.length ? (
          <div className="grid gap-6 md:grid-cols-2">
            {overview.apps.map((app) => (
              <ArrAppOverviewCard key={app.app_id} app={app} slug={arrAppSlugById(apps, app.app_id) ?? String(app.app_id)} now={now} onRan={() => refresh()} />
            ))}
          </div>
        ) : <p className="text-sm text-muted-foreground">No Arr apps yet.{canEdit && ' Add one to start.'}</p>}
      </section>
    </div>
  )
}

export default ArrAppsOverviewPage
