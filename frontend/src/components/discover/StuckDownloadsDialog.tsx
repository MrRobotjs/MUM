import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFloppyDisk, faHourglassHalf } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { ARR_APPS, type ArrKind, type ArrServer } from '../../lib/arrServers'
import {
  STUCK_LIMITS,
  saveStuckDownloads,
  startsRemoving,
  stuckChanged,
  stuckProblem,
  stuckValues,
  type StuckDownloads,
  type StuckSettings,
} from '../../lib/stuckDownloads'
import { SwitchRow } from './KeepSearchingDialog'
import { ConfirmAction } from '../users/AccountSettings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'

type Props = {
  kind: ArrKind
  server: ArrServer
  stuck: StuckDownloads | undefined
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: () => void
}

type NumberKey = keyof typeof STUCK_LIMITS

/**
 * Stuck downloads settings for one Radarr or Sonarr server: when a download
 * counts as stuck, how many checks in a row it may stay stuck, and whether
 * MUM only lists it or removes it, blocks the release and searches again.
 */
export const StuckDownloadsDialog = ({ kind, server, stuck, open, onOpenChange, onSaved }: Props) => {
  const app = ARR_APPS[kind]
  const { success, error: showError } = useAlerts()
  const [values, setValues] = useState<StuckSettings | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [saving, setSaving] = useState(false)

  // Each opening starts from the saved values.
  useEffect(() => {
    if (!open || !stuck) return
    setValues(stuckValues(stuck))
    setConfirming(false)
    // Reopening, not every refresh, resets the form.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, server.id])

  if (!stuck || !values) return null
  const set = <K extends keyof StuckSettings>(key: K, value: StuckSettings[K]) => setValues((current) => (current ? { ...current, [key]: value } : current))
  const problem = stuckProblem(values)
  const changed = stuckChanged(stuck, values)
  const formId = `stuck-downloads-${server.id}`

  const close = (next: boolean) => {
    if (saving) return
    onOpenChange(next)
  }

  const save = async () => {
    setSaving(true)
    try {
      await saveStuckDownloads(stuck, values)
      success(`Stuck downloads saved for ${server.name}.`)
      setConfirming(false)
      onOpenChange(false)
      onSaved()
    } catch (err) {
      setConfirming(false)
      showError(`Couldn’t save Stuck downloads: ${err instanceof Error ? err.message : 'Unknown error'}`)
      onSaved()
    } finally {
      setSaving(false)
    }
  }

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    if (problem || !changed || saving) return
    if (startsRemoving(stuck, values)) setConfirming(true)
    else void save()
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
    <>
      <ResponsiveDialog icon={faHourglassHalf}
        size="md"
        open={open && !confirming}
        onOpenChange={close}
        title={`Stuck downloads · ${server.name}`}
        description={`MUM checks ${app.name}’s download queue for downloads that stopped moving and can remove them so ${app.name} grabs another release.`}
        footer={[
          <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={saving}>
            Cancel
          </Button>,
          <Button key="save" type="submit" form={formId} disabled={problem !== null || !changed || saving}>
            {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}
            Save
          </Button>,
        ]}
      >
        <form id={formId} onSubmit={submit} className="space-y-6">
          <SwitchRow id={`${formId}-enabled`} label="Check for stuck downloads" hint={server.enabled ? `Runs on a schedule while ${server.name} is on.` : `${server.name} is off, so nothing runs until it’s turned on.`}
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
            <SwitchRow id={`${formId}-failed-imports`} label="Failed imports" hint={`Also count downloads ${app.name} couldn’t import. They’re always listed.`}
              checked={values.remove_failed_imports} onChange={(on) => set('remove_failed_imports', on)} />
          </div>

          <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
            <p className="text-xs uppercase tracking-wide text-muted-foreground">After removing</p>
            <SwitchRow id={`${formId}-search-again`} label="Search again" hint={`The release is blocked in ${app.name} and it searches for another one.`}
              checked={values.search_again} onChange={(on) => set('search_again', on)} />
          </div>
          {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
        </form>
      </ResponsiveDialog>

      <ConfirmAction open={confirming} onOpenChange={(next) => { if (!next) setConfirming(false) }} title={`Remove stuck downloads from ${server.name}?`}
        confirmLabel="Start removing" destructive busy={saving} onConfirm={() => void save()}>
        <p>MUM will delete stuck downloads from the download client, block their releases in {app.name}{values.search_again ? ' and search again' : ''}. Up to 10 are removed per check, and removals are recorded under your account.</p>
      </ConfirmAction>
    </>
  )
}

export default StuckDownloadsDialog
