import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faClapperboard, faFloppyDisk, faKey, faTrash } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { TMDB_SOURCES, removeTMDBKey, saveTMDBKey, tmdbKeyProblem, type TMDBSettings } from '../../lib/tmdbSettings'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'
import { ConfirmAction, SettingIcon } from '../users/AccountSettings'
import { cn } from '@/lib/utils'

/** The owner pastes their own key; saving checks it with TMDB first. */
const TMDBKeyDialog = ({ settings, open, onOpenChange, onSaved }: { settings: TMDBSettings; open: boolean; onOpenChange: (open: boolean) => void; onSaved: (next: TMDBSettings) => void }) => {
  const { success, error: showError } = useAlerts()
  const [key, setKey] = useState('')
  const [saving, setSaving] = useState(false)
  const problem = key.trim() === '' ? null : tmdbKeyProblem(key)

  const close = (next: boolean) => {
    if (saving) return
    if (!next) setKey('')
    onOpenChange(next)
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (saving || key.trim() === '' || problem) return
    setSaving(true)
    try {
      const next = await saveTMDBKey(settings, key)
      success('TMDB key saved. Discover uses it now.')
      setKey('')
      onOpenChange(false)
      onSaved(next)
    } catch (err) {
      showError(`Couldn’t save the TMDB key: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setSaving(false)
    }
  }

  return (
    <ResponsiveDialog icon={faKey}
      size="md"
      open={open}
      onOpenChange={close}
      title={settings.source === 'own' ? 'Replace your TMDB key' : 'Use your own TMDB key'}
      description="Discover uses this key instead of MUM’s. Create one free in your TMDB account under Settings → API."
      footer={[
        <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={saving}>Cancel</Button>,
        <Button key="save" type="submit" form="tmdb-key-form" disabled={saving || key.trim() === '' || problem !== null}>
          {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}Save
        </Button>,
      ]}
    >
      <form id="tmdb-key-form" onSubmit={submit} className="space-y-2">
        <Label htmlFor="tmdb-key">API Read Access Token</Label>
        <Input id="tmdb-key" type="password" autoComplete="off" maxLength={1024} value={key} onChange={(e) => setKey(e.target.value)} placeholder="eyJ…" required />
        <p className="text-xs text-muted-foreground">The longer value on TMDB’s API page. The shorter API Key works too. MUM checks it with TMDB before saving and never shows it again.</p>
        {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
      </form>
    </ResponsiveDialog>
  )
}

/**
 * TMDB on the Integrations page: which key Discover uses for titles and
 * posters. Every administrator sees it; only the owner can add or remove
 * their own key.
 */
export const TMDBIntegrationCard = ({ settings, onChanged }: { settings: TMDBSettings; onChanged: () => void }) => {
  const { success, error: showError } = useAlerts()
  const [editing, setEditing] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [busy, setBusy] = useState(false)
  const on = settings.source !== 'none'

  const remove = async () => {
    setBusy(true)
    try {
      await removeTMDBKey(settings)
      success(settings.built_in ? 'Your TMDB key was removed. Discover uses MUM’s key again.' : 'Your TMDB key was removed.')
      onChanged()
    } catch (err) {
      showError(`Couldn’t remove the TMDB key: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setRemoving(false)
      setBusy(false)
    }
  }

  return (
    <Card className="h-full">
      <CardHeader>
        <div className="flex items-start justify-between gap-4">
          <div className="flex min-w-0 items-center gap-3">
            <SettingIcon className="bg-teal-500/10 text-teal-500"><FontAwesomeIcon icon={faClapperboard} /></SettingIcon>
            <div className="min-w-0">
              <h2 className="text-lg font-semibold">TMDB</h2>
              <p className="truncate text-sm text-muted-foreground">{TMDB_SOURCES[settings.source]}</p>
            </div>
          </div>
          <span className={cn('shrink-0 text-sm', on ? 'text-foreground' : 'text-muted-foreground')}>{on ? 'On' : 'Off'}</span>
        </div>
      </CardHeader>
      <CardContent className="flex flex-1 flex-col gap-4">
        <p className="text-sm text-muted-foreground">
          Titles, posters and details for Discover. {on ? '' : 'Without a key, Discover searches through Radarr and Sonarr.'}
        </p>
        {settings.can_edit ? (
          <div className="mt-auto flex flex-wrap gap-2">
            <Button size="sm" onClick={() => setEditing(true)}><FontAwesomeIcon icon={faKey} />{settings.source === 'own' ? 'Replace key' : 'Use your own key'}</Button>
            {settings.source === 'own' ? (
              <Button size="sm" variant="ghost" className="text-destructive" onClick={() => setRemoving(true)} disabled={busy}><FontAwesomeIcon icon={faTrash} />Remove key</Button>
            ) : null}
          </div>
        ) : (
          <p className="mt-auto text-xs text-muted-foreground">Only the owner can change the TMDB key.</p>
        )}
      </CardContent>
      {settings.can_edit ? <TMDBKeyDialog settings={settings} open={editing} onOpenChange={setEditing} onSaved={() => onChanged()} /> : null}
      <ConfirmAction open={removing} onOpenChange={(open) => { if (!open) setRemoving(false) }} title="Remove your TMDB key?" confirmLabel="Remove key" destructive busy={busy} onConfirm={() => void remove()}>
        <p>{settings.built_in ? 'Discover goes back to MUM’s key.' : 'Discover searches through Radarr and Sonarr until another key is added.'}</p>
      </ConfirmAction>
    </Card>
  )
}

export default TMDBIntegrationCard
