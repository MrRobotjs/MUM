import { useEffect, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFlask, faPlug } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { ARR_APPS, arrConnectionChanged, arrConnectionOf, arrKeyNeeded, saveArrApp, testArrConnection, withArrConnection, type ArrApp, type ArrConnection } from '../../lib/arrApps'
import { CardActions } from '../common/CardActions'
import { UnsavedChangesBar } from '../common/UnsavedChangesBar'
import { TabHeading } from '../users/AccountSettings'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'

/**
 * An Arr app's Connection tab: how MUM reaches it and whether MUM uses it.
 * Save sits in the unsaved-changes bar; Save checks the connection again
 * before storing anything. Test reads the app with what's typed (or the
 * stored key at the stored address).
 */
export const ArrAppConnectionForm = ({ app, onSaved }: { app: ArrApp; onSaved: (saved: ArrApp) => void }) => {
  const { success, error: showError } = useAlerts()
  const [form, setForm] = useState<ArrConnection>(() => arrConnectionOf(app))
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null)
  const run = useRef(0)
  const name = ARR_APPS[app.kind].name

  // A newer save (here or elsewhere) starts the form again from what's saved.
  useEffect(() => {
    setForm(arrConnectionOf(app))
    setResult(null)
  }, [app])

  const set = <K extends keyof ArrConnection>(key: K, value: ArrConnection[K]) => {
    if (key === 'url' || key === 'api_key') {
      run.current++
      setTesting(false)
      setResult(null)
    }
    setForm((current) => ({ ...current, [key]: value }))
  }

  const dirty = arrConnectionChanged(app, form)
  const keyNeeded = arrKeyNeeded(form, app)

  const test = async () => {
    const id = ++run.current
    setTesting(true)
    setResult(null)
    try {
      const found = await testArrConnection(app.kind, form, app)
      if (id === run.current) setResult({ ok: true, text: `Connected · ${name} ${found.version}` })
    } catch (err) {
      if (id === run.current) setResult({ ok: false, text: err instanceof Error ? err.message : 'Test failed' })
    } finally {
      if (id === run.current) setTesting(false)
    }
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!dirty || saving || keyNeeded || form.name.trim() === '') return
    setSaving(true)
    try {
      const saved = await saveArrApp(app.kind, withArrConnection(app, { ...form, name: form.name.trim() }), app)
      success(`${saved.name} saved.`)
      onSaved(saved)
    } catch (err) {
      showError(`Couldn’t save ${app.name}: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setSaving(false)
    }
  }

  const formId = `arr-app-connection-${app.id}`
  return (
    <form id={formId} onSubmit={submit} className="space-y-6">
      <Card>
        <CardHeader><TabHeading icon={faPlug} title="Connection" description={`How MUM reaches ${app.name}.`} /></CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor={`${formId}-name`}>Name</Label>
            <Input id={`${formId}-name`} maxLength={100} value={form.name} onChange={(e) => set('name', e.target.value)} required />
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${formId}-url`}>Address</Label>
            <Input id={`${formId}-url`} type="url" maxLength={512} value={form.url} onChange={(e) => set('url', e.target.value)} required />
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${formId}-key`}>API key</Label>
            <Input id={`${formId}-key`} type="password" autoComplete="off" maxLength={256} value={form.api_key} onChange={(e) => set('api_key', e.target.value)}
              placeholder={keyNeeded ? `From ${name} → Settings → General` : 'Saved; enter a new key to replace it'} required={keyNeeded} />
            {keyNeeded ? <p className="text-xs text-muted-foreground">Enter the API key again for a new address.</p> : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${formId}-link`}>Link address (optional)</Label>
            <Input id={`${formId}-link`} type="url" maxLength={512} value={form.link_url} onChange={(e) => set('link_url', e.target.value)} placeholder={`https://${app.kind}.example.com`} />
            <p className="text-xs text-muted-foreground">Where links to {name} go, if people reach it at a different address than MUM does.</p>
          </div>
          <div className="flex items-start justify-between gap-4">
            <div>
              <Label htmlFor={`${formId}-enabled`}>On</Label>
              <p className="text-xs text-muted-foreground">MUM uses this app only while it’s on: no requests, searches or download checks while it’s off.</p>
            </div>
            <Switch id={`${formId}-enabled`} checked={form.enabled} onCheckedChange={(on) => set('enabled', on === true)} />
          </div>
          {result ? <p className={result.ok ? 'text-sm text-status-success' : 'text-sm text-destructive'}>{result.text}</p> : null}
          <CardActions>
            <Button type="button" variant="outline" onClick={() => void test()} disabled={testing || saving || keyNeeded || form.url.trim() === ''}>
              {testing ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFlask} />}Test connection
            </Button>
          </CardActions>
        </CardContent>
      </Card>
      <UnsavedChangesBar dirty={dirty} saving={saving} formId={formId} onReset={() => { run.current++; setForm(arrConnectionOf(app)); setResult(null); setTesting(false) }} />
    </form>
  )
}

export default ArrAppConnectionForm
