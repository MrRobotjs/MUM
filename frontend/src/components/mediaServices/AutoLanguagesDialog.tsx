import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faClockRotateLeft, faFloppyDisk, faLanguage, faSliders } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useMediaQuery } from '../../store/mediaQueryStore'
import {
  AUTO_LANGUAGE_TRIGGERS,
  autoLanguagesChanged,
  autoLanguagesProblem,
  autoLanguageValues,
  fetchAutoLanguages,
  saveAutoLanguages,
  type AutoLanguages,
  type AutoLanguageSettings,
} from '../../lib/autoLanguages'
import { SwitchRow } from '../discover/KeepSearchingDialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

type Props = {
  server: { id: number; server_nickname: string }
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved?: () => void
}

const LEVELS = { show: 'The whole show', season: 'Only that season' } as const
const STRATEGIES = { next: 'The episodes after it', all: 'Every other episode' } as const

type Tab = 'settings' | 'changes'

/**
 * Auto Languages for one Plex server: when someone picks an audio or
 * subtitle track, MUM picks the same for them on the show's other episodes.
 * Shows what it changed recently.
 */
export const AutoLanguagesDialog = ({ server, open, onOpenChange, onSaved }: Props) => {
  const { success, error: showError } = useAlerts()
  const { formatTimestamp, formatRelative } = useAccountDisplay()
  const [saved, setSaved] = useState<AutoLanguages | null>(null)
  const [values, setValues] = useState<AutoLanguageSettings | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [tab, setTab] = useState<Tab>('settings')
  const desktop = useMediaQuery('(min-width: 1024px)')

  // Each opening reads the saved settings again.
  useEffect(() => {
    if (!open) return
    let current = true
    setSaved(null)
    setValues(null)
    setLoadError(null)
    setTab('settings')
    fetchAutoLanguages(server.id)
      .then((data) => { if (current) { setSaved(data); setValues(autoLanguageValues(data)) } })
      .catch((err) => { if (current) setLoadError(err instanceof Error ? err.message : 'Auto Languages unavailable') })
    return () => { current = false }
  }, [open, server.id])

  const set = <K extends keyof AutoLanguageSettings>(key: K, value: AutoLanguageSettings[K]) => setValues((v) => (v ? { ...v, [key]: value } : v))
  const problem = values ? autoLanguagesProblem(values) : null
  const changed = saved && values ? autoLanguagesChanged(saved, values) : false
  const formId = `auto-languages-${server.id}`

  const close = (next: boolean) => {
    if (saving) return
    onOpenChange(next)
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!saved || !values || problem || !changed || saving) return
    setSaving(true)
    try {
      await saveAutoLanguages(saved, values)
      success(`Auto Languages saved for ${server.server_nickname}.`)
      onOpenChange(false)
      onSaved?.()
    } catch (err) {
      showError(`Couldn’t save Auto Languages: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setSaving(false)
    }
  }

  const tabs = [
    { value: 'settings', label: 'Settings', icon: faSliders, hint: 'When someone picks an audio or subtitle track, MUM picks the same for them on the show’s other episodes. It changes only that person’s choice.' },
    { value: 'changes', label: 'Recent changes', icon: faClockRotateLeft, hint: 'The last tracks MUM picked on this server.' },
  ] as const
  const selectedTab = tabs.find((item) => item.value === tab) ?? tabs[0]

  const settingsPanel = values ? (
    <div className="space-y-6">
      <SwitchRow id={`${formId}-enabled`} label="Auto Languages" hint="Applies to everyone on this server."
        checked={values.enabled} onChange={(on) => set('enabled', on)} />

      <div className="space-y-4 rounded-lg border border-border bg-surface p-4">
        <p className="text-xs uppercase tracking-wide text-muted-foreground">Episodes that follow a choice</p>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor={`${formId}-level`}>Update</Label>
            <Select value={values.update_level} onValueChange={(v) => set('update_level', v as AutoLanguageSettings['update_level'])}>
              <SelectTrigger id={`${formId}-level`} className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(LEVELS).map(([value, text]) => <SelectItem key={value} value={value}>{text}</SelectItem>)}</SelectContent>
            </Select>
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${formId}-strategy`}>Which episodes</Label>
            <Select value={values.update_strategy} onValueChange={(v) => set('update_strategy', v as AutoLanguageSettings['update_strategy'])}>
              <SelectTrigger id={`${formId}-strategy`} className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(STRATEGIES).map(([value, text]) => <SelectItem key={value} value={value}>{text}</SelectItem>)}</SelectContent>
            </Select>
          </div>
        </div>
      </div>

      <div className="space-y-4 rounded-lg border border-border bg-surface p-4">
        <p className="text-xs uppercase tracking-wide text-muted-foreground">When</p>
        <SwitchRow id={`${formId}-play`} label="When an episode plays" hint="Follows the tracks someone is watching with."
          checked={values.on_play} onChange={(on) => set('on_play', on)} />
        <SwitchRow id={`${formId}-new`} label="When a new episode is added" hint="Gives it each person’s tracks from the episode they watched last."
          checked={values.on_new_episodes} onChange={(on) => set('on_new_episodes', on)} />
        <SwitchRow id={`${formId}-nightly`} label="Nightly check" hint="Catches up on the last day’s watches and new episodes."
          checked={values.nightly} onChange={(on) => set('nightly', on)} />
        {values.nightly ? (
          <div className="space-y-2">
            <Label htmlFor={`${formId}-time`}>Nightly check time</Label>
            <Input id={`${formId}-time`} type="time" className="w-40" value={values.nightly_time} onChange={(e) => set('nightly_time', e.target.value)} />
            <p className="text-xs text-muted-foreground">In the time zone MUM runs in.</p>
          </div>
        ) : null}
      </div>

      <div className="space-y-2">
        <Label htmlFor={`${formId}-label`}>Skip shows labelled</Label>
        <Input id={`${formId}-label`} value={values.skip_label} maxLength={100} onChange={(e) => set('skip_label', e.target.value)} />
        <p className="text-xs text-muted-foreground">Add this label to a show in Plex to leave its tracks alone. Leave it empty to check every show.</p>
      </div>
      {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
    </div>
  ) : null

  const changesPanel = saved ? (
    saved.changes.length === 0 ? (
      <div className="flex min-h-55 flex-col items-center justify-center gap-3 p-6 text-center text-sm text-muted-foreground">
        <div className="flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary"><FontAwesomeIcon icon={faClockRotateLeft} className="size-5" /></div>
        <p>Nothing changed yet.</p>
      </div>
    ) : (
      <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
        {saved.changes.map((c, i) => (
          <li key={`${c.occurred_at}-${i}`} className="space-y-1 p-3 text-sm">
            <div className="flex items-baseline justify-between gap-2">
              <span className="min-w-0 truncate font-medium">{c.show}</span>
              <span className="shrink-0 text-xs text-muted-foreground" title={formatTimestamp(c.occurred_at)}>{formatRelative(c.occurred_at)}</span>
            </div>
            <p className="text-muted-foreground">
              {c.user} · {AUTO_LANGUAGE_TRIGGERS[c.trigger]} · {c.updated} {c.updated === 1 ? 'episode' : 'episodes'}
            </p>
            <p className="text-xs text-muted-foreground">Audio {c.audio} · Subtitles {c.subtitles}</p>
          </li>
        ))}
      </ul>
    )
  ) : null

  const panel = (
    <div className="space-y-4">
      <div>
        <h4 className="flex items-center gap-2 text-lg font-medium">
          <FontAwesomeIcon icon={selectedTab.icon} className="text-sm text-primary" />
          {selectedTab.label}
        </h4>
        <p className="text-sm text-muted-foreground">{selectedTab.hint}</p>
      </div>
      {selectedTab.value === 'settings' ? settingsPanel : changesPanel}
    </div>
  )

  // Desktop: the tabs are a sidebar beside the chosen tab. Only the tab's
  // column scrolls, so the sidebar never moves.
  const sidebarBody = (
    <div className="flex h-full min-h-0 gap-6">
      <nav aria-label="Auto Languages sections" className="w-56 shrink-0 space-y-1 overflow-y-auto rounded-lg bg-muted/20 p-3">
        {tabs.map((item) => {
          const selected = item.value === selectedTab.value
          return (
            <button
              key={item.value}
              type="button"
              aria-current={selected ? 'true' : undefined}
              onClick={() => setTab(item.value)}
              className={`flex w-full items-start gap-3 rounded-md px-3 py-2 text-left text-sm transition-colors ${
                selected ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
              }`}
            >
              <FontAwesomeIcon icon={item.icon} className={`mt-0.5 w-4 shrink-0 ${selected ? 'text-primary' : ''}`} />
              <span className="min-w-0">{item.label}</span>
              {item.value === 'settings' && changed ? <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-primary" aria-label="Settings have unsaved changes" /> : null}
              {item.value === 'changes' && saved && saved.changes.length > 0 ? <span className="ml-auto text-xs text-muted-foreground">{saved.changes.length}</span> : null}
            </button>
          )
        })}
      </nav>
      <div className="min-h-0 min-w-0 flex-1 overflow-y-auto pr-2">{panel}</div>
    </div>
  )

  // Tablets and phones keep a dropdown above the chosen tab.
  const dropdownBody = (
    <div className="space-y-6 py-4">
      <Select value={selectedTab.value} onValueChange={(v) => setTab(v as Tab)}>
        <SelectTrigger aria-label="Auto Languages section" className="h-11 w-full"><SelectValue /></SelectTrigger>
        <SelectContent>
          {tabs.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              <FontAwesomeIcon icon={item.icon} className="mr-2" />
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {panel}
    </div>
  )

  return (
    <ResponsiveDialog
      size="lg"
      open={open}
      onOpenChange={close}
      title={
        <div className="flex items-center gap-3">
          <div className="flex size-9 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faLanguage} className="text-primary" />
          </div>
          <span>Auto Languages · {server.server_nickname}</span>
        </div>
      }
      description="When someone picks an audio or subtitle track in Plex, MUM picks the same for them on the show’s other episodes. It changes only that person’s choice."
      footer={[
        <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={saving}>
          Cancel
        </Button>,
        <Button key="save" type="submit" form={formId} disabled={!values || problem !== null || !changed || saving}>
          {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}
          Save
        </Button>,
      ]}
      contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
      headerClassName="-mx-6 -mt-6 rounded-t-lg border-b border-border bg-surface-raised px-6 py-3 [&>p]:sr-only"
      footerClassName="-mx-6 -mb-6 rounded-b-lg border-t border-border bg-surface-raised px-6 py-3"
      bodyClassName={desktop ? 'min-h-0 max-h-none flex-1 overflow-hidden' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2'}
    >
      {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}
      {!values || !saved ? (
        loadError ? null : <div className="flex justify-center py-8"><Spinner className="size-6" /></div>
      ) : (
        // The form wraps both tabs so Save works from either one.
        <form id={formId} onSubmit={(e) => void submit(e)} className={desktop ? 'h-full min-h-0' : undefined}>
          {desktop ? sidebarBody : dropdownBody}
        </form>
      )}
    </ResponsiveDialog>
  )
}

export default AutoLanguagesDialog
