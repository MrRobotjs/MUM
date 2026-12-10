import { useState } from 'react'
import useSWR from 'swr'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleExclamation, faCompass, faInbox } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { useAlerts } from '../contexts'
import { useAuth } from '../contexts/AuthContext'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Spinner } from '@/components/ui/spinner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { appPaths } from '../router/appLinks'
import { cn } from '@/lib/utils'
import { useArrServers } from '../hooks/useArrServers'
import { RequestServers } from '../components/discover/RequestServers'
import { RequestLimitsCard } from '../components/discover/RequestLimitsCard'
import {
  DISCOVER_SETTINGS_PATH, discoverSettingsChanged, discoverSettingsForm, discoverSettingsProblem, fetchDiscoverSettings, saveDiscoverSettings,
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
  const { refresh: refreshSession } = useAuth()
  const [form, setForm] = useState<DiscoverSettingsForm>(() => discoverSettingsForm(saved))
  const [saving, setSaving] = useState(false)
  const arr = useArrServers()
  // Requests need a default server that is on; say which part is missing.
  const arrMissing = (kind: 'radarr' | 'sonarr') => {
    const name = kind === 'radarr' ? 'Radarr' : 'Sonarr'
    return arr.servers.some((s) => s.kind === kind) ? `Turn on a default ${name} server first.` : `Add a ${name} server below first.`
  }
  const problem = discoverSettingsProblem(form, saved)
  const dirty = discoverSettingsChanged(form, saved)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!dirty || saving) return
    if (problem) {
      showError(problem)
      return
    }
    setSaving(true)
    try {
      await saveDiscoverSettings(form, saved.revision)
      await Promise.all([refresh(), refreshSession()])
      success(form.enabled ? 'Discover saved.' : 'Discover turned off.')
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
              <CardDescription>Browse and search movies and shows</CardDescription>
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
          <div className="flex items-center gap-3">
            <CardIcon icon={faInbox} />
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">Requests</CardTitle>
              <CardDescription>Let people ask for what’s missing; approved requests go to Radarr or Sonarr</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {form.enabled ? null : <p className="rounded-lg bg-muted/40 px-4 py-3 text-sm text-muted-foreground">Discover is off, so nobody can request. Radarr and Sonarr stay connected for Keep searching.</p>}
          <div className="overflow-hidden rounded-lg border border-border/70">
            <div className="space-y-2 border-b border-border/70 bg-muted/40 p-4">
              <div className="flex items-center gap-3">
                <Switch id="requests-movies" checked={form.movies} disabled={saving || !form.enabled || (!form.movies && !saved.radarrReady)} onCheckedChange={(movies) => setForm((prev) => ({ ...prev, movies }))} />
                <Label htmlFor="requests-movies" className="font-normal cursor-pointer">Movies</Label>
              </div>
              <Readiness ready={saved.radarrReady}>{saved.radarrReady ? 'Approved movie requests go to Radarr.' : `${arrMissing('radarr')}${form.movies ? ' Until then, movies can’t be requested.' : ''}`}</Readiness>
            </div>
            <RequestServers kind="radarr" servers={arr.servers} loading={arr.loading} error={arr.error} />
          </div>
          <div className="overflow-hidden rounded-lg border border-border/70">
            <div className="space-y-2 border-b border-border/70 bg-muted/40 p-4">
              <div className="flex items-center gap-3">
                <Switch id="requests-tv" checked={form.tv} disabled={saving || !form.enabled || (!form.tv && !saved.sonarrReady)} onCheckedChange={(tv) => setForm((prev) => ({ ...prev, tv }))} />
                <Label htmlFor="requests-tv" className="font-normal cursor-pointer">TV Shows</Label>
              </div>
              <Readiness ready={saved.sonarrReady}>{saved.sonarrReady ? 'Approved show requests go to Sonarr.' : `${arrMissing('sonarr')}${form.tv ? ' Until then, shows can’t be requested.' : ''}`}</Readiness>
            </div>
            <RequestServers kind="sonarr" servers={arr.servers} loading={arr.loading} error={arr.error} />
          </div>
          {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
          <p className="text-xs text-muted-foreground">With both off, people can browse without requesting. Roles decide who may request. Without a media server library for a type, MUM marks requests ready when Radarr or Sonarr has the files.</p>
        </CardContent>
      </Card>
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(discoverSettingsForm(saved))} formId="discover-settings-form" />
    </form>
  )
}

/**
 * Settings → Discover: browsing, which media types can be requested, and the
 * Radarr and Sonarr servers requests go to, and how much each person may request.
 */
export const AdminSettingsDiscoverPage = () => {
  const { data, error, mutate } = useSWR(DISCOVER_SETTINGS_PATH, fetchDiscoverSettings)
  return (
    <div className="space-y-6">
      <PageHeader title="Discover" description="Whether people can browse movies and shows, which they can request, and where requests go." />
      {error ? (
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
      <RequestLimitsCard />
    </div>
  )
}

export default AdminSettingsDiscoverPage
