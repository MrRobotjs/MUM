import { useState } from 'react'
import { Link, Navigate, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChartLine, faTrash } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ArrAppConnectionForm } from '../components/arrApps/ArrAppConnectionForm'
import { ArrAppStatusLine } from '../components/arrApps/ArrAppStatusLine'
import { ArrMark } from '../components/arrApps/ArrMark'
import { KeepSearchingForm } from '../components/arrApps/KeepSearchingForm'
import { StuckDownloadsForm } from '../components/arrApps/StuckDownloadsForm'
import { ConfirmAction } from '../components/users/AccountSettings'
import { useAlerts } from '../contexts'
import { useAuth } from '../contexts/AuthContext'
import { useArrApps } from '../hooks/useArrApps'
import { useKeepSearching } from '../hooks/useKeepSearching'
import { useStuckDownloads } from '../hooks/useStuckDownloads'
import { ARR_APPS, arrAppSlug, deleteArrApp, findArrApp, type ArrApp } from '../lib/arrApps'
import { arrAppSettingsTabs } from '../lib/arrAppSettings'
import { appLinks, type ArrAppSettingsTab } from '../router/appLinks'
import { HOME_PATH, canOpenPage } from '../router/routePaths'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

const TABS: { key: ArrAppSettingsTab; label: string }[] = [
  { key: 'connection', label: 'Connection' },
  { key: 'keep-searching', label: 'Keep searching' },
  { key: 'stuck-downloads', label: 'Stuck downloads' },
]

/** Settings → Arr Apps → one app: Connection, Keep searching and Stuck downloads, and removing it. Each shows for whoever can change it. */
export const AdminSettingsArrAppPage = () => {
  const { hasPermission } = useAuth()
  const canOpen = canOpenPage('/admin/settings/arr-apps', hasPermission)
  const tabs = TABS.filter((t) => arrAppSettingsTabs(hasPermission).includes(t.key))
  const { appId } = useParams({ strict: false }) as { appId?: string }
  const { tab: asked = 'connection' } = useSearch({ strict: false }) as { tab?: ArrAppSettingsTab }
  const navigate = useNavigate()
  const { success, error: showError } = useAlerts()
  const { apps, loading, error, refresh } = useArrApps(canOpen)
  const [removing, setRemoving] = useState(false)
  const [busy, setBusy] = useState(false)
  if (!canOpen) return <Navigate to={HOME_PATH} replace />
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading && apps.length === 0) return <Skeleton className="h-28 w-full rounded-xl" />
  const app = appId ? findArrApp(apps, appId) : undefined
  if (!app) return <Alert><AlertDescription>This Arr app wasn't found. It may have been renamed or removed.</AlertDescription></Alert>
  const slug = arrAppSlug(apps, app)
  const tab = tabs.some((t) => t.key === asked) ? asked : tabs[0]?.key

  const saved = async (next: ArrApp) => {
    const list = (await refresh()) ?? apps
    const nextSlug = arrAppSlug(list, next)
    if (nextSlug !== appId) void navigate({ ...appLinks.arrAppSettings(nextSlug, tab), replace: true })
  }

  const remove = async () => {
    setBusy(true)
    try {
      await deleteArrApp(app)
      success(`${app.name} removed.`)
      await refresh()
      void navigate(appLinks.arrAppsSettings())
    } catch (err) {
      showError(`Couldn’t remove ${app.name}: ${(err as Error).message}`)
    } finally {
      setRemoving(false)
      setBusy(false)
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title={app.name} icon={<ArrMark kind={app.kind} className="size-9" />} description={<ArrAppStatusLine app={app} />}
        actions={
          <>
            <Button variant="outline" asChild><Link {...appLinks.arrApp(slug)}><FontAwesomeIcon icon={faChartLine} />View activity</Link></Button>
            {hasPermission('remove_arr_apps') && <Button variant="ghost" className="text-destructive" onClick={() => setRemoving(true)} disabled={busy}><FontAwesomeIcon icon={faTrash} />Remove</Button>}
          </>
        } />
      {tab && <Tabs value={tab} onValueChange={(value) => void navigate({ ...appLinks.arrAppSettings(slug, value as ArrAppSettingsTab), replace: true })}>
        <TabsList className="w-full justify-start overflow-x-auto">
          {tabs.map((t) => <TabsTrigger key={t.key} value={t.key}>{t.label}</TabsTrigger>)}
        </TabsList>
        <TabsContent value="connection" className="pt-5"><ArrAppConnectionForm app={app} onSaved={(next) => void saved(next)} /></TabsContent>
        <TabsContent value="keep-searching" className="pt-5"><KeepSearchingPanel app={app} /></TabsContent>
        <TabsContent value="stuck-downloads" className="pt-5"><StuckDownloadsPanel app={app} /></TabsContent>
      </Tabs>}
      <ConfirmAction open={removing} onOpenChange={(open) => { if (!open) setRemoving(false) }} title={`Remove ${app.name}?`}
        confirmLabel="Remove app" destructive busy={busy} onConfirm={() => void remove()}>
        <p>MUM stops using this app and forgets its API key. Nothing changes in {ARR_APPS[app.kind].name} itself.</p>
      </ConfirmAction>
    </div>
  )
}

/** The Keep searching tab once its settings have loaded. */
const KeepSearchingPanel = ({ app }: { app: ArrApp }) => {
  const { searches, error, refresh } = useKeepSearching()
  const view = searches.find((s) => s.app_id === app.id)
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (!view) return <Skeleton className="h-64 w-full rounded-xl" />
  return <KeepSearchingForm app={app} view={view} onSaved={() => refresh()} />
}

/** The Stuck downloads tab once its settings have loaded. */
const StuckDownloadsPanel = ({ app }: { app: ArrApp }) => {
  const { stuck, error, refresh } = useStuckDownloads()
  const view = stuck.find((s) => s.app_id === app.id)
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (!view) return <Skeleton className="h-64 w-full rounded-xl" />
  return <StuckDownloadsForm app={app} view={view} onSaved={() => refresh()} />
}

export default AdminSettingsArrAppPage
