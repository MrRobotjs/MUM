import { useEffect, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFloppyDisk, faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { ARR_APPS, arrValuesFromServer, testArrConnection, type ArrKind, type ArrServer } from '../../lib/arrServers'
import {
  KEEP_SEARCHING_LIMITS,
  SEARCH_BY,
  keepSearchingChanged,
  keepSearchingProblem,
  keepSearchingValues,
  saveKeepSearching,
  type KeepSearching,
  type KeepSearchingSettings,
} from '../../lib/keepSearching'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'

type Props = {
  kind: ArrKind
  server: ArrServer
  search: KeepSearching | undefined
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: () => void
}

type NumberKey = keyof typeof KEEP_SEARCHING_LIMITS

export const SwitchRow = ({ id, label, hint, checked, onChange }: { id: string; label: string; hint: string; checked: boolean; onChange: (on: boolean) => void }) => (
  <div className="flex items-start justify-between gap-4">
    <div>
      <Label htmlFor={id}>{label}</Label>
      <p className="text-xs text-muted-foreground">{hint}</p>
    </div>
    <Switch id={id} checked={checked} onCheckedChange={(on) => onChange(on === true)} />
  </div>
)

/**
 * Keep searching settings for one Radarr or Sonarr server: how many missing
 * titles and upgrades each run asks for, how often, the hourly limit and
 * which titles are left alone.
 */
export const KeepSearchingDialog = ({ kind, server, search, open, onOpenChange, onSaved }: Props) => {
  const app = ARR_APPS[kind]
  const { success, error: showError } = useAlerts()
  const [values, setValues] = useState<KeepSearchingSettings | null>(null)
  const [tags, setTags] = useState<{ id: number; label: string }[] | null>(null)
  const [tagsError, setTagsError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const run = useRef(0)

  // Each opening starts from the saved values and reads the server's tags.
  useEffect(() => {
    if (!open || !search) return
    setValues(keepSearchingValues(search))
    setTags(null)
    setTagsError(null)
    const id = ++run.current
    testArrConnection(kind, arrValuesFromServer(server), server)
      .then((result) => { if (id === run.current) setTags(result.tags) })
      .catch((err) => { if (id === run.current) setTagsError(err instanceof Error ? err.message : 'Couldn’t read tags') })
    return () => {
      run.current++
    }
    // Reopening, not every refresh, resets the form.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, server.id])

  if (!search || !values) return null
  const set = <K extends keyof KeepSearchingSettings>(key: K, value: KeepSearchingSettings[K]) => setValues((current) => (current ? { ...current, [key]: value } : current))
  const problem = keepSearchingProblem(kind, values)
  const changed = keepSearchingChanged(search, values)
  const formId = `keep-searching-${server.id}`

  const close = (next: boolean) => {
    if (saving) return
    onOpenChange(next)
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (problem || !changed || saving) return
    setSaving(true)
    try {
      await saveKeepSearching(kind, search, values)
      success(`Keep searching saved for ${server.name}.`)
      onOpenChange(false)
      onSaved()
    } catch (err) {
      showError(`Couldn’t save Keep searching: ${err instanceof Error ? err.message : 'Unknown error'}`)
      onSaved()
    } finally {
      setSaving(false)
    }
  }

  const number = (key: NumberKey, label: string, hint: string) => {
    const [min, max] = KEEP_SEARCHING_LIMITS[key]
    const value = values[key]
    return (
      <div className="space-y-2">
        <Label htmlFor={`${formId}-${key}`}>{label}</Label>
        <Input id={`${formId}-${key}`} type="number" inputMode="numeric" min={min} max={max} step={1} value={value === null || Number.isNaN(value) ? '' : value}
          onChange={(e) => set(key, e.target.value === '' ? Number.NaN : Number(e.target.value))} />
        <p className="text-xs text-muted-foreground">{hint}</p>
      </div>
    )
  }

  const toggleTag = (id: number) => set('skip_tags', values.skip_tags.includes(id) ? values.skip_tags.filter((t) => t !== id) : [...values.skip_tags, id])
  // Tags already chosen stay listed even when the server can't be read.
  const tagList = tags ?? values.skip_tags.map((id) => ({ id, label: `Tag ${id}` }))

  return (
    <ResponsiveDialog icon={faMagnifyingGlass}
      size="md"
      open={open}
      onOpenChange={close}
      title={`Keep searching · ${server.name}`}
      description={`MUM asks ${app.name} to search for a few missing ${app.media} at a time, so indexers aren’t flooded.`}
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
        <SwitchRow id={`${formId}-enabled`} label="Keep searching" hint={server.enabled ? `Runs on a schedule while ${server.name} is on.` : `${server.name} is off, so nothing runs until it’s turned on.`}
          checked={values.enabled} onChange={(on) => set('enabled', on)} />

        <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
          <p className="text-xs uppercase tracking-wide text-muted-foreground">Each run</p>
          <div className="grid gap-4 sm:grid-cols-2">
            {number('missing_per_run', kind === 'radarr' ? 'Missing movies' : 'Missing items', 'Searched per run, 0 to 50. Requests that haven’t arrived yet are searched first.')}
            {number('upgrades_per_run', 'Upgrades', 'Titles below their quality cutoff, 0 to 50.')}
            {number('interval_minutes', 'Every (minutes)', '1 minute to 7 days.')}
            {number('hourly_cap', 'Hourly limit', 'Searches per hour at most, 1 to 200.')}
          </div>
          {kind === 'sonarr' ? (
            <div className="space-y-2">
              <Label>Search for</Label>
              <Select value={values.search_by} onValueChange={(v) => set('search_by', v)}>
                <SelectTrigger className="w-full" aria-label="Search for"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {SEARCH_BY.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">Missing episodes of one season count as one search when searching by season.</p>
            </div>
          ) : null}
        </div>

        <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
          <p className="font-medium">Daily schedule</p>
          <p className="text-xs text-muted-foreground">Times use the MUM server’s local timezone. Rules repeat daily; the latest rule applies until the next one, including overnight. Turning Keep searching off pauses all rules. An active search finishes before a new limit takes effect.</p>
          {values.schedule.map((rule, index) => (
            <div key={index} className="flex flex-wrap items-end gap-2">
              <div><Label htmlFor={`${formId}-time-${index}`}>Time</Label><Input id={`${formId}-time-${index}`} type="time" value={`${String(Math.floor(rule.minute / 60)).padStart(2, '0')}:${String(rule.minute % 60).padStart(2, '0')}`} onChange={e => { const [h, m] = e.target.value.split(':').map(Number); set('schedule', values.schedule.map((r, i) => i === index ? { ...r, minute: h * 60 + m } : r)) }} /></div>
              <div><Label>Action</Label><Select value={rule.action} onValueChange={(action: 'enable' | 'disable' | 'limit') => set('schedule', values.schedule.map((r, i) => i === index ? { ...r, action, limit: action === 'limit' ? 20 : 0 } : r))}><SelectTrigger aria-label="Scheduled action"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="enable">Enable</SelectItem><SelectItem value="disable">Disable</SelectItem><SelectItem value="limit">Set hourly limit</SelectItem></SelectContent></Select></div>
              {rule.action === 'limit' && <div><Label htmlFor={`${formId}-limit-${index}`}>Hourly limit</Label><Input id={`${formId}-limit-${index}`} type="number" min={1} max={200} value={rule.limit} onChange={e => set('schedule', values.schedule.map((r, i) => i === index ? { ...r, limit: Number(e.target.value) } : r))} /></div>}
              <Button type="button" variant="outline" onClick={() => set('schedule', values.schedule.filter((_, i) => i !== index))}>Remove</Button>
            </div>
          ))}
          <Button type="button" variant="outline" disabled={values.schedule.length >= 24} onClick={() => set('schedule', [...values.schedule, { minute: 0, action: 'enable', limit: 0 }])}>Add rule</Button>
        </div>

        <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
          <p className="text-xs uppercase tracking-wide text-muted-foreground">Leave alone</p>
          <SwitchRow id={`${formId}-monitored`} label="Unmonitored titles" hint={`Search only what’s monitored in ${app.name}.`} checked={values.monitored_only} onChange={(on) => set('monitored_only', on)} />
          <SwitchRow id={`${formId}-unreleased`} label="Unreleased titles" hint="Skip titles that aren’t out yet or have no release date." checked={values.skip_unreleased} onChange={(on) => set('skip_unreleased', on)} />
          <div className="grid gap-4 sm:grid-cols-2">
            {values.skip_unreleased ? number('release_delay_days', 'Wait after release (days)', 'Give releases time to appear, 0 to 365.') : null}
            {number('forget_hours', 'Search again after (hours)', 'A searched title waits this long, 1 to 2160.')}
          </div>
          <SwitchRow id={`${formId}-queue`} label="When the download queue is full" hint={`Pause while ${app.name}’s queue holds this many items or more.`}
            checked={values.queue_limit !== null} onChange={(on) => set('queue_limit', on ? 10 : null)} />
          {values.queue_limit !== null ? number('queue_limit', 'Queue limit', '0 to 10,000 items.') : null}
          <div className="space-y-2">
            <Label>Titles with these tags</Label>
            {tags === null && !tagsError ? (
              <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Reading tags…</div>
            ) : tagList.length === 0 ? (
              <p className="text-sm text-muted-foreground">{tagsError ? `Couldn’t read tags: ${tagsError}` : `${app.name} has no tags.`}</p>
            ) : (
              <>
                {tagsError ? <p className="text-xs text-destructive">Couldn’t read tags: {tagsError}</p> : null}
                <div className="flex flex-wrap gap-x-4 gap-y-2">
                  {tagList.map((t) => (
                    <Label key={t.id} className="flex cursor-pointer items-center gap-2 font-normal">
                      <Checkbox checked={values.skip_tags.includes(t.id)} onCheckedChange={() => toggleTag(t.id)} disabled={!values.skip_tags.includes(t.id) && values.skip_tags.length >= 20} />
                      {t.label}
                    </Label>
                  ))}
                </div>
              </>
            )}
          </div>
        </div>
        {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
      </form>
    </ResponsiveDialog>
  )
}

export default KeepSearchingDialog
