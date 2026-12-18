import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFloppyDisk } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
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

  // Each opening reads the saved settings again.
  useEffect(() => {
    if (!open) return
    let current = true
    setSaved(null)
    setValues(null)
    setLoadError(null)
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

  return (
    <ResponsiveDialog
      size="md"
      open={open}
      onOpenChange={close}
      title={`Auto Languages · ${server.server_nickname}`}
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
    >
      {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}
      {!values || !saved ? (
        loadError ? null : <div className="flex justify-center py-8"><Spinner className="size-6" /></div>
      ) : (
        <form id={formId} onSubmit={(e) => void submit(e)} className="space-y-6">
          <SwitchRow id={`${formId}-enabled`} label="Auto Languages" hint="Applies to everyone on this server."
            checked={values.enabled} onChange={(on) => set('enabled', on)} />

          <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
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

          <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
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

          <div className="space-y-2">
            <p className="text-xs uppercase tracking-wide text-muted-foreground">Recent changes</p>
            {saved.changes.length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing changed yet.</p>
            ) : (
              <ul className="divide-y divide-border/70 rounded-lg border border-border/70">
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
            )}
          </div>
        </form>
      )}
    </ResponsiveDialog>
  )
}

export default AutoLanguagesDialog
