import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faHourglassHalf, faRotate } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { ARR_APPS, type ArrApp } from '../../lib/arrApps'
import {
  STUCK_LIMITS,
  STUCK_STATES,
  checkStuckNow,
  describeStuckDownloads,
  saveStuckDownloads,
  startsRemoving,
  stuckEdited,
  stuckProblem,
  stuckValues,
  type StuckDownloads,
  type StuckSettings,
} from '../../lib/stuckDownloads'
import { CardActions } from '../common/CardActions'
import { SwitchRow } from '../common/SwitchRow'
import { UnsavedChangesBar } from '../common/UnsavedChangesBar'
import { Row } from '../library/LibraryOverview'
import { ConfirmAction, TabHeading } from '../users/AccountSettings'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'

type NumberKey = keyof typeof STUCK_LIMITS

/**
 * An Arr app's Stuck downloads tab: when a download counts as stuck, how many
 * checks in a row it may stay stuck, and whether MUM only lists it or removes
 * it, blocks the release and searches again. Save sits in the unsaved-changes
 * bar and asks first when it starts removing; Check now runs a check with
 * what's saved.
 */
export const StuckDownloadsForm = ({ app, view, onSaved }: { app: ArrApp; view: StuckDownloads; onSaved: () => unknown }) => {
  const name = ARR_APPS[app.kind].name
  const { success, error: showError } = useAlerts()
  const [values, setValues] = useState<StuckSettings>(() => stuckValues(view))
  const [confirming, setConfirming] = useState(false)
  const [saving, setSaving] = useState(false)
  const [checking, setChecking] = useState(false)

  // A newer save (here or elsewhere) starts the form again from what's saved.
  useEffect(() => {
    setValues(stuckValues(view))
    // Only a new revision resets the form; refreshed run results don't.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view.app_id, view.revision])

  const set = <K extends keyof StuckSettings>(key: K, value: StuckSettings[K]) => setValues((current) => ({ ...current, [key]: value }))
  const problem = stuckProblem(values)
  const dirty = stuckEdited(view, values)
  const formId = `stuck-downloads-${app.id}`

  const save = async () => {
    setSaving(true)
    try {
      await saveStuckDownloads(view, values)
      success(`Stuck downloads saved for ${app.name}.`)
      await onSaved()
    } catch (err) {
      showError(`Couldn’t save Stuck downloads: ${err instanceof Error ? err.message : 'Unknown error'}`)
      await onSaved()
    } finally {
      setConfirming(false)
      setSaving(false)
    }
  }

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!dirty || saving) return
    if (problem) {
      showError(problem)
      return
    }
    if (startsRemoving(view, values)) setConfirming(true)
    else void save()
  }

  const checkNow = async () => {
    setChecking(true)
    try {
      await checkStuckNow(view)
      success(`Checking ${app.name}’s queue now.`)
      await onSaved()
    } catch (err) {
      showError(`Couldn’t check now: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setChecking(false)
    }
  }

  const number = (key: NumberKey, label: string, hint: string) => {
    const [min, max] = STUCK_LIMITS[key]
    const value = values[key]
    return (
      <div className="space-y-2">
        <Label htmlFor={`${formId}-${key}`}>{label}</Label>
        <Input id={`${formId}-${key}`} type="number" inputMode="numeric" min={min} max={max} step={1} value={Number.isNaN(value) ? '' : value}
          onChange={(e) => set(key, e.target.value === '' ? Number.NaN : Number(e.target.value))} />
        <p className="text-xs text-muted-foreground">{hint}</p>
      </div>
    )
  }

  return (
    <form id={formId} onSubmit={submit} className="space-y-6">
      <Card>
        <CardHeader><TabHeading icon={faHourglassHalf} title="Stuck downloads" description={`MUM checks ${name}’s download queue for downloads that stopped moving and can remove them so ${name} grabs another release.`} /></CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-2 text-sm">
            <Row label="State">{`${STUCK_STATES[view.state]}${view.enabled && view.dry_run ? ' · dry run' : ''}`}</Row>
            {view.enabled ? <Row label="Each check">{describeStuckDownloads(view)}</Row> : null}
          </div>
          <SwitchRow id={`${formId}-enabled`} label="Check for stuck downloads" hint={app.enabled ? `Runs on a schedule while ${app.name} is on.` : `${app.name} is off, so nothing runs until it’s turned on.`}
            checked={values.enabled} onChange={(on) => set('enabled', on)} />
          <SwitchRow id={`${formId}-dry-run`} label="Dry run" hint="List what would be removed without removing anything. Turn this off once the list looks right."
            checked={values.dry_run} onChange={(on) => set('dry_run', on)} />

          <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
            <p className="text-xs uppercase tracking-wide text-muted-foreground">Stuck means</p>
            <div className="grid gap-4 sm:grid-cols-2">
              {number('strikes', 'Checks in a row', 'Stalled or no progress this many checks running, 1 to 10.')}
              {number('interval_minutes', 'Check every (minutes)', '5 minutes to 1 day.')}
              {number('max_download_minutes', 'Leave new downloads for (minutes)', 'Downloads younger than this are never counted, 0 to 10,080.')}
              {number('max_size_gb', 'Leave downloads above (GB)', 'Large downloads are never counted, 1 to 1,000.')}
            </div>
            <SwitchRow id={`${formId}-failed-imports`} label="Failed imports" hint={`Also count downloads ${name} couldn’t import. They’re always listed.`}
              checked={values.remove_failed_imports} onChange={(on) => set('remove_failed_imports', on)} />
          </div>

          <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
            <p className="text-xs uppercase tracking-wide text-muted-foreground">After removing</p>
            <SwitchRow id={`${formId}-search-again`} label="Search again" hint={`The release is blocked in ${name} and it searches for another one.`}
              checked={values.search_again} onChange={(on) => set('search_again', on)} />
          </div>
          {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
          <CardActions>
            <Button type="button" variant="outline" onClick={() => void checkNow()} disabled={checking || saving || dirty || !view.enabled || !app.enabled}>
              {checking ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faRotate} />}Check now
            </Button>
          </CardActions>
        </CardContent>
      </Card>
      <UnsavedChangesBar dirty={dirty} saving={saving} formId={formId} onReset={() => setValues(stuckValues(view))} />
      <ConfirmAction open={confirming} onOpenChange={(next) => { if (!next) setConfirming(false) }} title={`Remove stuck downloads from ${app.name}?`}
        confirmLabel="Start removing" destructive busy={saving} onConfirm={() => void save()}>
        <p>MUM will delete stuck downloads from the download client, block their releases in {name}{values.search_again ? ' and search again' : ''}. Up to 10 are removed per check, and removals are recorded under your account.</p>
      </ConfirmAction>
    </form>
  )
}

export default StuckDownloadsForm
