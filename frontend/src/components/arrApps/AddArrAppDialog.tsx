import { useEffect, useRef, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFlask, faPlus } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { useArrApps } from '../../hooks/useArrApps'
import { ARR_APPS, arrAppSlug, newArrAppValues, normalArrURL, saveArrApp, testArrConnection, type ArrInspection, type ArrKind } from '../../lib/arrApps'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

type Form = { kind: ArrKind; name: string; url: string; api_key: string }
const start: Form = { kind: 'radarr', name: 'Radarr', url: '', api_key: '' }

/**
 * Adds a Radarr or Sonarr app: its type, name, address and API key. Test
 * must reach it first; the app then opens on its own settings page, where
 * everything else can be changed. Its first quality profile and root folder
 * become its request settings until they're changed in Discover.
 */
export const AddArrAppDialog = ({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) => {
  const navigate = useNavigate()
  const { success, error: showError } = useAlerts()
  const { apps, refresh } = useArrApps()
  const [form, setForm] = useState<Form>(start)
  const [inspection, setInspection] = useState<ArrInspection | null>(null)
  const [testing, setTesting] = useState(false)
  const [testError, setTestError] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const run = useRef(0)
  const app = ARR_APPS[form.kind]

  useEffect(() => {
    if (!open) return
    setForm(start)
    setInspection(null)
    setTestError(null)
    return () => { run.current++ }
  }, [open])

  // A changed type, address or key makes the last test stale.
  const change = (next: Partial<Form>) => {
    if ('kind' in next || 'url' in next || 'api_key' in next) {
      run.current++
      setTesting(false)
      setInspection(null)
      setTestError(null)
    }
    setForm((current) => {
      const merged = { ...current, ...next }
      // The name follows the type until it's typed.
      if (next.kind && current.name === ARR_APPS[current.kind].name) merged.name = ARR_APPS[next.kind].name
      return merged
    })
  }

  const test = async () => {
    const id = ++run.current
    setTesting(true)
    setTestError(null)
    try {
      const result = await testArrConnection(form.kind, form)
      if (id === run.current) setInspection(result)
    } catch (err) {
      if (id === run.current) setTestError(err instanceof Error ? err.message : 'Test failed')
    } finally {
      if (id === run.current) setTesting(false)
    }
  }

  const close = (next: boolean) => {
    if (!adding) onOpenChange(next)
  }

  const ready = inspection !== null && !testing && form.name.trim() !== '' && !adding
  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!ready || !inspection) return
    setAdding(true)
    try {
      const first = !apps.some((a) => a.kind === form.kind && !a.is_4k)
      const saved = await saveArrApp(form.kind, newArrAppValues({ ...form, name: form.name.trim() }, inspection, first))
      const list = (await refresh()) ?? [...apps, saved]
      success(`${saved.name} added.`)
      onOpenChange(false)
      void navigate(appLinks.arrAppSettings(arrAppSlug(list, saved)))
    } catch (err) {
      showError(`Couldn’t add ${form.name.trim() || app.name}: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setAdding(false)
    }
  }

  const formId = 'add-arr-app'
  return (
    <ResponsiveDialog icon={faPlus} size="sm" open={open} onOpenChange={close} title="Add app"
      description="Connect Radarr for movies or Sonarr for TV shows. Everything else is set on the app’s page afterwards."
      footer={[
        <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={adding}>Cancel</Button>,
        <Button key="add" type="submit" form={formId} disabled={!ready}>{adding ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPlus} />}Add</Button>,
      ]}>
      <form id={formId} onSubmit={submit} className="space-y-4">
        <div className="space-y-2">
          <Label>Type</Label>
          <Select value={form.kind} onValueChange={(v) => change({ kind: v as ArrKind })}>
            <SelectTrigger className="w-full" aria-label="Type"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="radarr">Radarr (movies)</SelectItem>
              <SelectItem value="sonarr">Sonarr (TV shows)</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-2">
          <Label htmlFor={`${formId}-name`}>Name</Label>
          <Input id={`${formId}-name`} maxLength={100} value={form.name} onChange={(e) => change({ name: e.target.value })} required />
        </div>
        <div className="space-y-2">
          <Label htmlFor={`${formId}-url`}>Address</Label>
          <Input id={`${formId}-url`} type="url" maxLength={512} value={form.url} onChange={(e) => change({ url: e.target.value })}
            placeholder={form.kind === 'radarr' ? 'http://192.168.1.10:7878' : 'http://192.168.1.10:8989'} required />
        </div>
        <div className="space-y-2">
          <Label htmlFor={`${formId}-key`}>API key</Label>
          <Input id={`${formId}-key`} type="password" autoComplete="off" maxLength={256} value={form.api_key} onChange={(e) => change({ api_key: e.target.value })}
            placeholder={`From ${app.name} → Settings → General`} required />
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" variant="outline" onClick={() => void test()} disabled={testing || adding || normalArrURL(form.url) === '' || form.api_key === ''}>
            {testing ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFlask} />}Test connection
          </Button>
          {inspection ? <p className="text-sm text-status-success">Connected · {app.name} {inspection.version}</p> : null}
          {testError ? <p className="text-sm text-destructive">{testError}</p> : null}
        </div>
        {!inspection && !testError ? <p className="text-xs text-muted-foreground">Test the connection to add the app.</p> : null}
      </form>
    </ResponsiveDialog>
  )
}

export default AddArrAppDialog
