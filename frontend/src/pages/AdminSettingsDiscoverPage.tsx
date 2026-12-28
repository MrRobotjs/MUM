import { useState } from 'react'
import useSWR from 'swr'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleExclamation, faCompass, faInbox } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { useAlerts } from '../contexts'
import { useAuth } from '../contexts/AuthContext'
import { canOpenPage } from '../router/routePaths'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Spinner } from '@/components/ui/spinner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { appLinks, appPaths } from '../router/appLinks'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { useArrApps } from '../hooks/useArrApps'
import { RequestApps } from '../components/discover/RequestApps'
import { RequestLimitsCard } from '../components/discover/RequestLimitsCard'
import { SeerrImportCard } from '../components/discover/SeerrImportCard'
import {
  DISCOVER_SETTINGS_PATH, discoverSettingsChanged, discoverSettingsForm, fetchDiscoverSettings, saveDiscoverSettings,
  type DiscoverSettings, type DiscoverSettingsForm,
} from '../lib/discoverSettings'

// Whether something Discover or a request type needs is set up.
const Readiness = ({ ready, children }: { ready: boolean; children: React.ReactNode }) => (
  <p className={cn('flex items-center gap-2 text-xs', ready ? 'text-muted-foreground' : 'text-status-warning')}>
    <FontAwesomeIcon icon={ready ? faCircleCheck : faCircleExclamation} className={cn('h-3 w-3', ready && 'text-primary')} />
    <span>{children}</span>
  </p>
)

const integrationsLink = <Link to={appPaths.integrations} className="underline underline-offset-2">Integrations</Link>

const CardIcon = ({ icon }: { icon: typeof faCompass }) => (
  <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
    <FontAwesomeIcon icon={icon} className="size-5 text-primary" />
  </div>
)

function DiscoverSettingsFields({ saved, refresh }: { saved: DiscoverSettings; refresh: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const { refresh: refreshSession, hasPermission } = useAuth()
  const canChooseApps = hasPermission('edit_arr_apps')
  const [form, setForm] = useState<DiscoverSettingsForm>(() => discoverSettingsForm(saved))
  const [saving, setSaving] = useState(false)
  const arr = useArrApps(canChooseApps)
  const dirty = discoverSettingsChanged(form, saved)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!dirty || saving) return
    setSaving(true)
    try {
      await saveDiscoverSettings(form, saved.revision)
      await Promise.all([refresh(), refreshSession()])
      success(!form.enabled ? 'Discover turned off.' : form.requestsEnabled ? 'Discover saved.' : 'Discover saved. Requests are off.')
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form id="discover-settings-form" onSubmit={(e) => void submit(e)} className="space-y-6">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <CardIcon icon={faCompass} />
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">Discover</CardTitle>
              <CardDescription>Browse and search movies, shows and music</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-2">
          <div className="flex items-center gap-3">
            <Switch id="discover-enabled" checked={form.enabled} disabled={saving} onCheckedChange={(enabled) => setForm((prev) => ({ ...prev, enabled }))} />
            <Label htmlFor="discover-enabled" className="font-normal cursor-pointer">Turn on Discover</Label>
          </div>
          <p className="text-xs text-muted-foreground">Adds Discover to the sidebar, where people see whether a media server already has a title. Off, Discover and requests are hidden; requests made earlier are kept.</p>
          <Readiness ready={saved.tmdb}>{saved.tmdb ? 'TMDB is set up for Discover.' : <>Discover works best with a TMDB key; add one on {integrationsLink}.</>}</Readiness>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-3">
            <CardIcon icon={faInbox} />
            <div className="min-w-0 flex-1">
              <CardTitle className="mb-1 text-xl font-semibold">Requests</CardTitle>
              <CardDescription>Let people ask for what’s missing; approved requests go to your Arr apps</CardDescription>
            </div>
            {canOpenPage(appPaths.arrAppsSettings, hasPermission) && <Button type="button" variant="outline" size="sm" className="basis-full sm:basis-auto" asChild><Link {...appLinks.arrAppsSettings()}>Manage Arr Apps</Link></Button>}
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <div className="flex items-center gap-3">
              <Switch id="requests-enabled" checked={form.requestsEnabled} disabled={saving || !form.enabled} onCheckedChange={(requestsEnabled) => setForm((prev) => ({ ...prev, requestsEnabled }))} />
              <Label htmlFor="requests-enabled" className="cursor-pointer font-normal">Turn on requests</Label>
            </div>
            <p className="text-xs text-muted-foreground">Off, people can still browse Discover but can’t make new requests. Requests made earlier stay, and approved ones still go to your Arr apps.</p>
          </div>
          {!form.enabled ? (
            <p className="rounded-lg bg-muted/40 px-4 py-3 text-sm text-muted-foreground">Discover is off, so nobody can request. Arr apps stay connected for Keep searching.</p>
          ) : saved.requestsEnabled ? (
            <div className="space-y-2">
              <Readiness ready={saved.radarrReady}>{saved.radarrReady ? 'Movies can be requested: they go to the Radarr app that takes requests.' : 'Movies can’t be requested until a Radarr app that’s on takes requests.'}</Readiness>
              <Readiness ready={saved.sonarrReady}>{saved.sonarrReady ? 'TV shows can be requested: they go to the Sonarr app that takes requests.' : 'TV shows can’t be requested until a Sonarr app that’s on takes requests.'}</Readiness>
              <Readiness ready={saved.lidarrReady}>{saved.lidarrReady ? 'Albums can be requested: they go to the Lidarr app that takes requests.' : 'Albums can’t be requested until a Lidarr app that’s on takes requests.'}</Readiness>
            </div>
          ) : null}
          {canChooseApps && <RequestApps apps={arr.apps} loading={arr.loading} error={arr.error} onChanged={() => Promise.all([arr.refresh(), refresh(), refreshSession()])} />}
          <p className="text-xs text-muted-foreground">One app of each type takes standard requests and one takes 4K requests (albums have no 4K); turning one on turns the other off. With none taking requests, people can browse without requesting. Roles decide who may request. Without a media server library for a type, MUM marks requests ready when the Arr app has the files; albums a media server doesn’t recognise are marked ready a day after Lidarr has them.</p>
        </CardContent>
      </Card>
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(discoverSettingsForm(saved))} formId="discover-settings-form" />
    </form>
  )
}

/** Which Arr apps take requests, for people who can change those apps but not the rest of Discover. */
function RequestAppsCard() {
  const { refresh: refreshSession } = useAuth()
  const arr = useArrApps()
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <CardIcon icon={faInbox} />
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Requests</CardTitle>
            <CardDescription>Choose the Arr apps approved requests go to</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent><RequestApps apps={arr.apps} loading={arr.loading} error={arr.error} onChanged={() => Promise.all([arr.refresh(), refreshSession()])} /></CardContent>
    </Card>
  )
}

/**
 * Settings → Discover: browsing, the Arr apps that take
 * requests and what MUM sends them, how much each person may request, and
 * importing from Seerr.
 */
export const AdminSettingsDiscoverPage = () => {
  const { hasPermission, isAdministrator } = useAuth()
  const canSetUp = hasPermission('discover_settings')
  const { data, error, mutate } = useSWR(canSetUp ? DISCOVER_SETTINGS_PATH : null, fetchDiscoverSettings)
  return (
    <div className="space-y-6">
      <PageHeader title="Discover" description="Whether people can browse movies, shows and music, which they can request, and where requests go." />
      {!canSetUp ? <RequestAppsCard /> : error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load Discover settings</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : !data ? (
        <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading Discover settings...</div>
      ) : (
        <DiscoverSettingsFields key={data.revision} saved={data} refresh={() => mutate()} />
      )}
      {canSetUp && <RequestLimitsCard />}
      {isAdministrator && <SeerrImportCard />}
    </div>
  )
}

export default AdminSettingsDiscoverPage
