import { useEffect, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faMagnifyingGlass, faPlay } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { ARR_APPS, arrValuesFromApp, takesRequests, testArrConnection, type ArrApp } from '../../lib/arrApps'
import {
  ALBUM_SEARCH_MODES,
  KEEP_SEARCHING_LIMITS,
  KEEP_SEARCHING_STATES,
  SEARCH_MODES,
  SEARCH_ORDERS,
  describeKeepSearching,
  keepSearchingEdited,
  keepSearchingProblem,
  keepSearchingValues,
  saveKeepSearching,
  searchNow,
  type KeepSearching,
  type KeepSearchingNumber,
  type KeepSearchingSettings,
  type KeepSearchingTagFilter,
} from '../../lib/keepSearching'
import { CardActions } from '../common/CardActions'
import { InfoButton } from '../common/InfoButton'
import { SwitchRow } from '../common/SwitchRow'
import { UnsavedChangesBar } from '../common/UnsavedChangesBar'
import { Row } from '../library/LibraryOverview'
import { TabHeading } from '../users/AccountSettings'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

type Tag = { id: number; label: string }

/**
 * An Arr app's Keep searching tab: three passes (missing, below cutoff and
 * upgrades), each with its own batch, cooldown, hourly cap and tag exclude,
 * then what applies to them all. Save sits in the unsaved-changes bar; Run now
 * starts a run with what's saved.
 */
export const KeepSearchingForm = ({ app, view, onSaved }: { app: ArrApp; view: KeepSearching; onSaved: () => unknown }) => {
  const name = ARR_APPS[app.kind].name
  const media = ARR_APPS[app.kind].searches
  // An album can have some of its tracks; a movie or episode is there or not.
  const missing = app.kind === 'lidarr' ? 'that aren’t complete yet' : 'that have no file yet'
  const requests = takesRequests(app.kind)
  const { success, error: showError } = useAlerts()
  const [values, setValues] = useState<KeepSearchingSettings>(() => keepSearchingValues(view))
  const [tags, setTags] = useState<Tag[] | null>(null)
  const [tagsError, setTagsError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [running, setRunning] = useState(false)
  const read = useRef(0)

  // A newer save (here or elsewhere) starts the form again from what's saved.
  useEffect(() => {
    setValues(keepSearchingValues(view))
    // Only a new revision resets the form; refreshed run results don't.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view.app_id, view.revision])

  // The tag filters choose from the app's own tags.
  useEffect(() => {
    const id = ++read.current
    setTags(null)
    setTagsError(null)
    testArrConnection(app.kind, arrValuesFromApp(app), app)
      .then((result) => { if (id === read.current) setTags(result.tags) })
      .catch((err) => { if (id === read.current) setTagsError(err instanceof Error ? err.message : 'Couldn’t read tags') })
    return () => {
      read.current++
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app.id])

  const set = <K extends keyof KeepSearchingSettings>(key: K, value: KeepSearchingSettings[K]) => setValues((current) => ({ ...current, [key]: value }))
  const problem = keepSearchingProblem(values)
  const dirty = keepSearchingEdited(view, values)
  const formId = `keep-searching-${app.id}`

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!dirty || saving) return
    if (problem) {
      showError(problem)
      return
    }
    setSaving(true)
    try {
      await saveKeepSearching(view, values)
      success(`Keep searching saved for ${app.name}.`)
    } catch (err) {
      showError(`Couldn’t save Keep searching: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      await onSaved()
      setSaving(false)
    }
  }

  const runNow = async () => {
    setRunning(true)
    try {
      await searchNow(view)
      success(`Searching ${app.name} now.`)
      await onSaved()
    } catch (err) {
      showError(`Couldn’t start a run: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setRunning(false)
    }
  }

  const number = (key: KeepSearchingNumber, label: string, hint: string) => {
    const [min, max] = KEEP_SEARCHING_LIMITS[key]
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

  const choice = (key: 'sonarr_search_mode' | 'upgrade_sonarr_search_mode' | 'lidarr_search_mode' | 'upgrade_lidarr_search_mode' | 'search_order', label: string, options: readonly { value: string; label: string }[], hint: string) => (
    <div className="space-y-2">
      <Label>{label}</Label>
      <Select value={values[key]} onValueChange={(v) => set(key, v)}>
        <SelectTrigger className="w-full" aria-label={label}><SelectValue /></SelectTrigger>
        <SelectContent>{options.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}</SelectContent>
      </Select>
      <p className="text-xs text-muted-foreground">{hint}</p>
    </div>
  )

  const tagFilter = (key: KeepSearchingTagFilter, label: string, hint: string) => {
    const chosen = values[key]
    // Tags already chosen stay listed even when the app can't be read.
    const list = tags ?? chosen.map((id) => ({ id, label: `Tag ${id}` }))
    const toggle = (id: number) => set(key, chosen.includes(id) ? chosen.filter((t) => t !== id) : [...chosen, id])
    return (
      <div className="space-y-2">
        <Label>{label}</Label>
        {tags === null && !tagsError ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Reading tags…</div>
        ) : list.length === 0 ? (
          <p className="text-sm text-muted-foreground">{tagsError ? `Couldn’t read tags: ${tagsError}` : `${name} has no tags.`}</p>
        ) : (
          <>
            {tagsError ? <p className="text-xs text-destructive">Couldn’t read tags: {tagsError}</p> : null}
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {list.map((t) => (
                <Label key={t.id} className="flex cursor-pointer items-center gap-2 font-normal">
                  <Checkbox checked={chosen.includes(t.id)} onCheckedChange={() => toggle(t.id)} disabled={!chosen.includes(t.id) && chosen.length >= 32} />
                  {t.label}
                </Label>
              ))}
            </div>
          </>
        )}
        <p className="text-xs text-muted-foreground">{hint}</p>
      </div>
    )
  }

  const section = (title: string, info: { title: string; body: React.ReactNode }, children: React.ReactNode) => (
    <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
      <div className="flex items-center gap-1">
        <p className="text-xs uppercase tracking-wide text-muted-foreground">{title}</p>
        <InfoButton title={info.title}>{info.body}</InfoButton>
      </div>
      {children}
    </div>
  )

  return (
    <form id={formId} onSubmit={(e) => void submit(e)} className="space-y-6">
      <Card>
        <CardHeader><TabHeading icon={faMagnifyingGlass} title="Keep searching" description={`Asks ${name} to search again for what’s missing or could be better, a little at a time so indexers aren’t flooded.`} /></CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-2 text-sm">
            <Row label="State">{KEEP_SEARCHING_STATES[view.state]}</Row>
            {view.enabled ? <Row label="Each run">{describeKeepSearching(app.kind, view)}</Row> : null}
          </div>
          <SwitchRow id={`${formId}-enabled`} label="Keep searching" hint={app.enabled ? `Runs on a schedule while ${app.name} is on.` : `${app.name} is off, so nothing runs until it’s turned on.`}
            checked={values.enabled} onChange={(on) => set('enabled', on)} />

          {section('Missing', { title: 'Missing search', body: <>
            <p>Each run asks {name} to search for a few monitored {media} {missing}.{requests ? ' Requests that haven’t arrived are searched first and use the same batch.' : ''}</p>
            <p>A searched title waits for its cooldown before it’s searched again. New releases wait for the post-release grace first, so indexers have time to list them.</p>
            <p>The hot retry window searches brand-new releases more often: for that many hours after the grace, a title waits the hot retry interval instead of its cooldown. Run now doesn’t wait for the interval.</p>
            {app.kind === 'sonarr' ? <p>Episode search asks for each missing episode. Season-context search asks for the episode’s whole season, which suits releases that come as season packs.</p> : null}
            {app.kind === 'lidarr' ? <p>Album search asks for each missing album. Artist-context search asks for all of the artist’s monitored albums at once, which suits discographies but uses more of the indexers’ limits. Albums without a release date are searched too.</p> : null}
          </> }, <>
            <SwitchRow id={`${formId}-missing`} label="Enable missing search" hint={`Search for monitored ${media} ${missing}.${requests ? ' Requests that haven’t arrived go first.' : ''}`}
              checked={values.missing_enabled} onChange={(on) => set('missing_enabled', on)} />
            <div className="grid gap-4 sm:grid-cols-2">
              {number('batch_size', 'Batch Size', 'Searched per run, 1 to 250.')}
              {number('sleep_interval_mins', 'Sleep (minutes)', 'Wait between runs, 1 to 525,600.')}
              {number('hourly_cap', 'Hourly Cap', 'Missing searches in any hour at most; 0 means no cap.')}
              {number('cooldown_days', 'Cooldown (days)', 'A searched title waits this long before it’s searched again, 0 to 3,650.')}
              {number('post_release_grace_hrs', 'Post-Release Grace (hrs)', 'Give a new release time to reach indexers, 0 to 8,760.')}
              {number('missing_hot_retry_window_hrs', 'Hot Retry Window (hrs)', 'After the grace, retry new releases more often for this long; 0 turns it off.')}
              {number('missing_hot_retry_interval_hrs', 'Hot Retry Interval (hrs)', 'How often a new release is retried during the window.')}
            </div>
            {app.kind === 'sonarr' ? choice('sonarr_search_mode', 'Sonarr missing search mode', SEARCH_MODES, 'Season-context search asks for the episode’s whole season, which suits season packs.') : null}
            {app.kind === 'lidarr' ? choice('lidarr_search_mode', 'Lidarr missing search mode', ALBUM_SEARCH_MODES, 'Artist-context search asks for all of the artist’s monitored albums at once.') : null}
            {tagFilter('tag_filter_missing_exclude', 'Missing Tag Exclude', 'Titles with these tags are left out of the missing search.')}
          </>)}

          {section('Cutoff', { title: 'Cutoff search', body: <>
            <p>Looks for {media} whose file is below the quality profile’s cutoff, so {name} can grab a better release.</p>
            <p>It has its own batch, cooldown and hourly cap, so it never uses up the missing search’s.{app.kind === 'lidarr' ? ' It always searches one album at a time.' : ''}</p>
          </> }, <>
            <SwitchRow id={`${formId}-cutoff`} label="Enable cutoff search" hint="Search for titles whose file is below the quality profile’s cutoff."
              checked={values.cutoff_enabled} onChange={(on) => set('cutoff_enabled', on)} />
            <div className="grid gap-4 sm:grid-cols-2">
              {number('cutoff_batch_size', 'Cutoff Batch', 'Searched per run, 1 to 250.')}
              {number('cutoff_cooldown_days', 'Cutoff Cooldown', 'Days before a title is searched again, 0 to 3,650.')}
              {number('cutoff_hourly_cap', 'Cutoff Cap', 'Cutoff searches in any hour at most; 0 means no cap.')}
            </div>
            {tagFilter('tag_filter_cutoff_exclude', 'Cutoff Tag Exclude', 'Titles with these tags are left out of the cutoff search.')}
          </>)}

          {section('Upgrade', { title: 'Upgrade search', body: <>
            <p>Searches again for {media} that already meet the cutoff, in case a better release appeared. It goes through the library slowly on purpose.</p>
            <p>At most 5 are searched per run and 5 per hour, and a title waits at least 7 days before it’s searched again, whatever is saved here.</p>
            {app.kind === 'sonarr' ? <p>Each run looks at the next few monitored series (the series window), then moves on, so the whole library comes round in turn.</p> : null}
          </> }, <>
            <SwitchRow id={`${formId}-upgrade`} label="Enable upgrade search" hint="Search again for titles that already meet the cutoff, in case a better release appeared."
              checked={values.upgrade_enabled} onChange={(on) => set('upgrade_enabled', on)} />
            <div className="grid gap-4 sm:grid-cols-2">
              {number('upgrade_batch_size', 'Upgrade Batch', 'Searched per run; at most 5 are used.')}
              {number('upgrade_cooldown_days', 'Upgrade Cooldown (days)', 'Days before a title is searched again, 7 to 3,650.')}
              {number('upgrade_hourly_cap', 'Upgrade Hourly Cap', 'Upgrade searches in any hour; at most 5 are used, 0 means no cap.')}
              {app.kind === 'sonarr' ? number('upgrade_series_window_size', 'Upgrade Series Window (per cycle)', 'Series looked at per run, 1 to 100.') : null}
            </div>
            {app.kind === 'sonarr' ? choice('upgrade_sonarr_search_mode', 'Sonarr upgrade search mode', SEARCH_MODES, 'Season-context search asks for the episode’s whole season.') : null}
            {app.kind === 'lidarr' ? choice('upgrade_lidarr_search_mode', 'Lidarr upgrade search mode', ALBUM_SEARCH_MODES, 'Artist-context search asks for all of the artist’s monitored albums at once.') : null}
            {tagFilter('tag_filter_upgrade_exclude', 'Upgrade Tag Exclude', 'Titles with these tags are left out of the upgrade search.')}
          </>)}

          {section('Schedule & filters', { title: 'Schedule & filters', body: <>
            <p>Queue Limit skips a run while {name}’s download queue holds that many items. Titles already downloading are always skipped, without a cooldown.</p>
            <p>Allowed Search Window takes ranges such as 09:00-12:00,18:00-23:00 in the MUM server’s local time. The start is included and the end isn’t; 22:00-06:00 runs over midnight.</p>
            <p>Random order spreads searches across the whole list. Chronological starts with the oldest releases and carries on from where the last run stopped.</p>
            <p>Tag Filter · Include searches only titles with one of its tags; Exclude leaves titles out of every search. Each search can exclude more tags of its own.{app.kind === 'lidarr' ? ' Lidarr’s tags belong to artists, so they cover all of an artist’s albums.' : ''}</p>
          </> }, <>
            <div className="grid gap-4 sm:grid-cols-2">
              {number('queue_limit', 'Queue Limit', `Skip a run while ${name}’s download queue holds this many items; 0 turns it off.`)}
              <div className="space-y-2">
                <Label htmlFor={`${formId}-window`}>Allowed Search Window</Label>
                <Input id={`${formId}-window`} value={values.allowed_time_window} maxLength={200} placeholder="22:00-06:00"
                  onChange={(e) => set('allowed_time_window', e.target.value)} />
                <p className="text-xs text-muted-foreground">Only search within these times, in the MUM server’s local time. Leave blank to search at any time.</p>
              </div>
            </div>
            {choice('search_order', 'Search Order', SEARCH_ORDERS, 'Random spreads searches across the library; chronological works through it oldest first.')}
            {tagFilter('tag_filter_include', 'Tag Filter · Include', 'Only titles with one of these tags are searched. Leave all unticked to search everything.')}
            {tagFilter('tag_filter_exclude', 'Tag Filter · Exclude', 'Titles with these tags are never searched.')}
          </>)}

          {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
          <CardActions>
            <Button type="button" variant="outline" onClick={() => void runNow()} disabled={running || saving || dirty || !view.enabled || !app.enabled}>
              {running ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPlay} />}Run now
            </Button>
          </CardActions>
        </CardContent>
      </Card>
      <UnsavedChangesBar dirty={dirty} saving={saving} formId={formId} onReset={() => setValues(keepSearchingValues(view))} />
    </form>
  )
}

export default KeepSearchingForm
