import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faPlus, faSliders } from '@fortawesome/free-solid-svg-icons'
import { useNavigate } from '@tanstack/react-router'
import { useAlerts } from '../../contexts'
import { ARR_APPS, arrRequestSettingsSummary, hasRequestSettings, setArrTakesRequests, type ArrApp } from '../../lib/arrApps'
import { appLinks } from '../../router/appLinks'
import { ARR_LOOK, ArrIcon } from '../arrApps/ArrMark'
import { RequestSettingsDialog } from './RequestSettingsDialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'

type Props = { apps: ArrApp[]; loading: boolean; error?: unknown; onChanged: () => unknown }

const order = (a: ArrApp, b: ArrApp) => a.kind.localeCompare(b.kind) || Number(a.is_4k) - Number(b.is_4k) || a.name.localeCompare(b.name)

/**
 * Settings → Discover → Requests: a card for every Arr app, whether it
 * takes its type's requests (one app per type and quality does), and the way
 * into what MUM sends it.
 */
export const RequestApps = ({ apps, loading, error, onChanged }: Props) => {
  const navigate = useNavigate()
  const { success, error: showError } = useAlerts()
  const [busy, setBusy] = useState<number | null>(null)
  const [editing, setEditing] = useState<ArrApp | null>(null)

  const toggle = async (app: ArrApp, on: boolean) => {
    setBusy(app.id)
    try {
      await setArrTakesRequests(app, on)
      const item = ARR_APPS[app.kind].item
      success(on ? `${app.name} takes ${app.is_4k ? '4K ' : ''}${item} requests now.` : `${app.name} no longer takes requests.`)
      await onChanged()
    } catch (err) {
      showError(`Couldn’t change ${app.name}: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setBusy(null)
    }
  }

  if (error) return <p className="text-sm text-destructive">Couldn’t load the Arr apps: {(error as Error).message}</p>
  if (loading) return <Skeleton className="h-20 w-full" />
  if (apps.length === 0) {
    return (
      <div className="flex flex-wrap items-center gap-4 rounded-lg border border-border/70 p-4">
        <div className="min-w-0 flex-1">
          <h3 className="font-semibold">No Arr apps yet</h3>
          <p className="text-sm text-muted-foreground">Add an Arr app to send approved requests to it.</p>
        </div>
        <Button type="button" variant="outline" size="sm" className="basis-full sm:basis-auto" onClick={() => navigate(appLinks.arrAppsSettings())}>
          <FontAwesomeIcon icon={faPlus} />Add apps
        </Button>
      </div>
    )
  }
  return (
    <>
      <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {[...apps].sort(order).map((app) => {
          return (
            <li key={app.id} className="flex flex-col gap-3 rounded-xl border border-border/70 p-4">
              <div className="flex flex-wrap items-start gap-3">
                <ArrIcon kind={app.kind} />
                <div className="min-w-0 flex-1 space-y-1">
                  <h3 className="truncate font-semibold">{app.name}</h3>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Badge variant="secondary" className={cn('px-1.5 py-0 text-[11px]', ARR_LOOK[app.kind].tint, ARR_LOOK[app.kind].text)}>{ARR_APPS[app.kind].requests}</Badge>
                    {app.is_4k ? <Badge variant="secondary" className="px-1.5 py-0 text-[11px]">4K</Badge> : null}
                    {app.enabled ? null : <span className="text-xs text-muted-foreground">App off</span>}
                  </div>
                </div>
                <Switch aria-label="Takes requests" checked={app.is_default} disabled={busy !== null || (!app.is_default && !(app.enabled && hasRequestSettings(app)))} onCheckedChange={(on) => void toggle(app, on)} />
              </div>
              <p className="text-sm text-muted-foreground">
                {app.is_default ? arrRequestSettingsSummary(app) : 'Off: this app gets no requests.'}
                {app.is_default ? null : !app.enabled ? ' Turn the app on first.' : hasRequestSettings(app) ? null : ' Choose its request settings first.'}
              </p>
              <div className="mt-auto flex justify-end">
                <Button type="button" variant="outline" size="sm" className="w-full sm:w-auto" onClick={() => setEditing(app)}>
                  <FontAwesomeIcon icon={faSliders} />Request settings
                </Button>
              </div>
            </li>
          )
        })}
      </ul>
      {editing ? <RequestSettingsDialog app={editing} open onOpenChange={(open) => { if (!open) setEditing(null) }} onSaved={() => void onChanged()} /> : null}
    </>
  )
}

export default RequestApps
