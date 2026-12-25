import { useEffect, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFloppyDisk, faRotateRight, faSliders } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import {
  ARR_APPS,
  MINIMUM_AVAILABILITY,
  SERIES_TYPES,
  arrValuesFromApp,
  isRequestDeletionMode,
  requestSettingsChosen,
  saveArrApp,
  testArrConnection,
  type ArrApp,
  type ArrAppValues,
  type ArrInspection,
} from '../../lib/arrApps'
import { formatBytes } from '../../lib/plexResources'
import { SwitchRow } from '../common/SwitchRow'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

type Props = {
  app: ArrApp
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: () => void
}

/**
 * What MUM sends when it adds a requested title to an app: quality profile,
 * Lidarr's metadata profile, root folder, tags and the app's own options, and whether the app takes 4K
 * requests. Opening it reads what the app offers with the stored key; Save
 * checks again before storing anything.
 */
export const RequestSettingsDialog = ({ app, open, onOpenChange, onSaved }: Props) => {
  const kind = app.kind
  const name = ARR_APPS[kind].name
  const item = ARR_APPS[kind].item
  const deletionAction = {
    radarr: 'Also remove the movie',
    sonarr: 'Also unmonitor requested seasons',
    lidarr: 'Also unmonitor the album',
  }[kind]
  const { success, error: showError } = useAlerts()
  const [values, setValues] = useState<ArrAppValues>(() => arrValuesFromApp(app))
  const [inspection, setInspection] = useState<ArrInspection | null>(null)
  const [loading, setLoading] = useState(false)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const run = useRef(0)

  const set = <K extends keyof ArrAppValues>(key: K, value: ArrAppValues[K]) => setValues((current) => ({ ...current, [key]: value }))

  const load = async (current: ArrAppValues) => {
    const id = ++run.current
    setLoading(true)
    setLoadError(null)
    try {
      const result = await testArrConnection(kind, current, app)
      if (id !== run.current) return
      setInspection(result)
      // Drop choices the app no longer offers.
      setValues((v) => ({
        ...v,
        quality_profile_id: result.quality_profiles.some((p) => p.id === v.quality_profile_id) ? v.quality_profile_id : result.quality_profiles[0]?.id ?? null,
        metadata_profile_id: result.metadata_profiles.some((p) => p.id === v.metadata_profile_id) ? v.metadata_profile_id : result.metadata_profiles[0]?.id ?? null,
        root_folder: result.root_folders.some((f) => f.path === v.root_folder) ? v.root_folder : result.root_folders[0]?.path ?? '',
        tags: v.tags.filter((tag) => result.tags.some((t) => t.id === tag)),
      }))
    } catch (err) {
      if (id !== run.current) return
      setInspection(null)
      setLoadError(err instanceof Error ? err.message : `Couldn’t reach ${name}`)
    } finally {
      if (id === run.current) setLoading(false)
    }
  }

  // Each opening starts from the saved values and reads the app's choices.
  useEffect(() => {
    if (!open) return
    const start = arrValuesFromApp(app)
    setValues(start)
    setInspection(null)
    void load(start)
    return () => {
      run.current++
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, app])

  const ready = inspection !== null && !loading && requestSettingsChosen(kind, values)

  const close = (next: boolean) => {
    if (saving) return
    onOpenChange(next)
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!ready || saving) return
    setSaving(true)
    try {
      const saved = await saveArrApp(kind, values, app)
      success(`${saved.name}’s request settings saved.`)
      onOpenChange(false)
      onSaved()
    } catch (err) {
      showError(`Couldn’t save ${app.name}’s request settings: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setSaving(false)
    }
  }

  const formId = `request-settings-${app.id}`
  const toggleTag = (id: number) => set('tags', values.tags.includes(id) ? values.tags.filter((t) => t !== id) : [...values.tags, id])
  const placeholder = loading ? 'Loading…' : 'Not available'

  return (
    <ResponsiveDialog icon={faSliders}
      size="md"
      open={open}
      onOpenChange={close}
      title={`${app.name} request settings`}
      description={`How MUM handles requests for ${ARR_APPS[kind].media} in ${name}.`}
      footer={[
        <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={saving}>
          Cancel
        </Button>,
        <Button key="save" type="submit" form={formId} disabled={!ready || saving}>
          {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}
          Save
        </Button>,
      ]}
    >
      <form id={formId} onSubmit={submit} className="space-y-6">
        {loadError ? (
          <div className="flex flex-wrap items-center gap-3">
            <p className="flex-1 text-sm text-destructive">{loadError}</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void load(values)} disabled={loading}>
              <FontAwesomeIcon icon={faRotateRight} />Try again
            </Button>
          </div>
        ) : null}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="space-y-2">
            <Label>Quality profile</Label>
            <Select value={inspection && values.quality_profile_id ? String(values.quality_profile_id) : undefined} onValueChange={(v) => set('quality_profile_id', Number(v))} disabled={!inspection}>
              <SelectTrigger className="w-full" aria-label="Quality profile"><SelectValue placeholder={inspection ? 'Choose a profile' : placeholder} /></SelectTrigger>
              <SelectContent>
                {inspection?.quality_profiles.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </div>
          {kind === 'lidarr' ? (
            <div className="space-y-2">
              <Label>Metadata profile</Label>
              <Select value={inspection && values.metadata_profile_id ? String(values.metadata_profile_id) : undefined} onValueChange={(v) => set('metadata_profile_id', Number(v))} disabled={!inspection}>
                <SelectTrigger className="w-full" aria-label="Metadata profile"><SelectValue placeholder={inspection ? 'Choose a profile' : placeholder} /></SelectTrigger>
                <SelectContent>
                  {inspection?.metadata_profiles.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
          ) : null}
          <div className="space-y-2">
            <Label>Root folder</Label>
            <Select value={inspection && values.root_folder ? values.root_folder : undefined} onValueChange={(v) => set('root_folder', v)} disabled={!inspection}>
              <SelectTrigger className="w-full" aria-label="Root folder"><SelectValue placeholder={inspection ? 'Choose a folder' : placeholder} /></SelectTrigger>
              <SelectContent>
                {inspection?.root_folders.map((f) => <SelectItem key={f.path} value={f.path}>{f.path} ({formatBytes(f.free_space)} free)</SelectItem>)}
              </SelectContent>
            </Select>
          </div>
          {kind === 'radarr' ? (
            <div className="space-y-2">
              <Label>Minimum availability</Label>
              <Select value={values.minimum_availability} onValueChange={(v) => set('minimum_availability', v)}>
                <SelectTrigger className="w-full" aria-label="Minimum availability"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {MINIMUM_AVAILABILITY.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
          ) : kind === 'sonarr' ? (
            <div className="space-y-2">
              <Label>Series type</Label>
              <Select value={values.series_type} onValueChange={(v) => set('series_type', v)}>
                <SelectTrigger className="w-full" aria-label="Series type"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {SERIES_TYPES.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
          ) : null}
        </div>
        {inspection && inspection.root_folders.length === 0 ? <p className="text-xs text-destructive">{name} has no reachable root folder. Add one in {name} first.</p> : null}
        <div className="space-y-2">
          <Label>Tags (optional)</Label>
          {!inspection ? (
            <p className="text-sm text-muted-foreground">{loading ? `Loading ${name}’s tags…` : `${name}’s tags aren’t available.`}</p>
          ) : inspection.tags.length === 0 ? (
            <p className="text-sm text-muted-foreground">{name} has no tags.</p>
          ) : (
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {inspection.tags.map((t) => (
                <Label key={t.id} className="flex cursor-pointer items-center gap-2 font-normal">
                  <Checkbox checked={values.tags.includes(t.id)} onCheckedChange={() => toggleTag(t.id)} disabled={!values.tags.includes(t.id) && values.tags.length >= 20} />
                  {t.label}
                </Label>
              ))}
            </div>
          )}
        </div>
        <div className="space-y-4">
          {kind === 'sonarr' ? (
            <SwitchRow id={`${formId}-season-folders`} label="Season folders" hint="Put each season in its own folder." checked={values.season_folders} onChange={(on) => set('season_folders', on)} />
          ) : null}
          <SwitchRow id={`${formId}-search`} label="Search when added" hint={`Ask ${name} to search as soon as a title is added.`} checked={values.search_on_add} onChange={(on) => set('search_on_add', on)} />
          <SwitchRow id={`${formId}-tag-requests`} label="Tag requests" hint="Add a tag with the requester’s name to each title MUM adds." checked={values.tag_requests} onChange={(on) => set('tag_requests', on)} />
          {kind === 'lidarr' ? null : <SwitchRow id={`${formId}-4k`} label="4K app" hint={values.is_4k ? `Takes 4K ${item} requests instead of standard ones.` : `Takes standard ${item} requests.`} checked={values.is_4k} onChange={(on) => set('is_4k', on)} />}
        </div>
        <div className="space-y-2">
          <Label htmlFor={`${formId}-deletion`}>When deleting a request</Label>
          <Select value={values.request_deletion} onValueChange={(v) => { if (isRequestDeletionMode(v)) set('request_deletion', v) }}>
            <SelectTrigger id={`${formId}-deletion`} className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="mum">Delete from MUM only</SelectItem>
              <SelectItem value="both">{deletionAction}</SelectItem>
              <SelectItem value="ask">Ask each time</SelectItem>
            </SelectContent>
          </Select>
          <p className="text-sm text-muted-foreground">
            {values.request_deletion === 'mum' ? `${name} stays unchanged.` : kind === 'radarr' ? 'Removing a movie stops Radarr from tracking it.' : kind === 'sonarr'
              ? 'Sonarr keeps the series and stops monitoring only the requested seasons.'
              : 'Lidarr keeps the artist and stops monitoring only the requested album.'}
            {' '}Existing files are kept. Active downloads may continue.
          </p>
        </div>
      </form>
    </ResponsiveDialog>
  )
}

export default RequestSettingsDialog
