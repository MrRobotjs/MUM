import { useEffect, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFlask, faFloppyDisk, faServer } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import {
  ARR_APPS,
  MINIMUM_AVAILABILITY,
  SERIES_TYPES,
  arrKeyNeeded,
  arrValuesFromServer,
  emptyArrValues,
  saveArrServer,
  testArrConnection,
  type ArrInspection,
  type ArrKind,
  type ArrServer,
  type ArrServerValues,
} from '../../lib/arrServers'
import { formatBytes } from '../../lib/plexResources'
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
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The server being edited; left out when adding one. */
  server?: ArrServer
  /** The other servers of this kind, to tell whether this one must be a default. */
  others: ArrServer[]
  onSaved: () => void
}

const SwitchRow = ({ id, label, hint, checked, onChange, disabled }: { id: string; label: string; hint: string; checked: boolean; onChange: (on: boolean) => void; disabled?: boolean }) => (
  <div className="flex items-start justify-between gap-4">
    <div>
      <Label htmlFor={id}>{label}</Label>
      <p className="text-xs text-muted-foreground">{hint}</p>
    </div>
    <Switch id={id} checked={checked} onCheckedChange={(on) => onChange(on === true)} disabled={disabled} />
  </div>
)

/**
 * Adds or edits a Radarr or Sonarr server: its address and API key, then the
 * defaults MUM uses when it adds a title (quality profile, root folder, tags
 * and the app's own options). Test reads what the server offers; Save checks
 * the connection again before storing anything.
 */
export const ArrServerDialog = ({ kind, open, onOpenChange, server, others, onSaved }: Props) => {
  const first = others.length === 0
  const app = ARR_APPS[kind]
  const { success, error: showError } = useAlerts()
  const [values, setValues] = useState<ArrServerValues>(() => (server ? arrValuesFromServer(server) : emptyArrValues(first)))
  const [inspection, setInspection] = useState<ArrInspection | null>(null)
  const [testing, setTesting] = useState(false)
  const [testError, setTestError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const run = useRef(0)

  // The only server of its quality (standard or 4K) is that quality's default.
  const firstOfQuality = !others.some((s) => s.is_4k === values.is_4k)

  const set = <K extends keyof ArrServerValues>(key: K, value: ArrServerValues[K]) => setValues((current) => ({ ...current, [key]: value }))

  const test = async (current: ArrServerValues) => {
    const id = ++run.current
    setTesting(true)
    setTestError(null)
    try {
      const result = await testArrConnection(kind, current, server)
      if (id !== run.current) return
      setInspection(result)
      // Drop choices the server no longer offers.
      setValues((v) => ({
        ...v,
        quality_profile_id: result.quality_profiles.some((p) => p.id === v.quality_profile_id) ? v.quality_profile_id : result.quality_profiles[0]?.id ?? null,
        root_folder: result.root_folders.some((f) => f.path === v.root_folder) ? v.root_folder : result.root_folders[0]?.path ?? '',
        tags: v.tags.filter((tag) => result.tags.some((t) => t.id === tag)),
      }))
    } catch (err) {
      if (id !== run.current) return
      setInspection(null)
      setTestError(err instanceof Error ? err.message : 'Test failed')
    } finally {
      if (id === run.current) setTesting(false)
    }
  }

  // Each opening starts from the saved values; editing tests with the stored key
  // straight away so the choices show their names.
  useEffect(() => {
    if (!open) return
    const start = server ? arrValuesFromServer(server) : emptyArrValues(first)
    setValues(start)
    setInspection(null)
    setTestError(null)
    if (server) void test(start)
    return () => {
      run.current++
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, server, first])

  // A changed address or key makes the last test stale.
  const changeConnection = (key: 'url' | 'api_key', value: string) => {
    run.current++
    setTesting(false)
    setInspection(null)
    set(key, value)
  }

  const keyNeeded = arrKeyNeeded(values, server)
  const ready = inspection !== null && !testing && values.name.trim() !== '' && values.quality_profile_id !== null && values.root_folder !== '' && !keyNeeded

  const close = (next: boolean) => {
    if (saving) return
    onOpenChange(next)
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!ready || saving) return
    setSaving(true)
    try {
      const saved = await saveArrServer(kind, { ...values, is_default: values.is_default || firstOfQuality }, server)
      success(`${saved.name} ${server ? 'saved' : 'added'}.`)
      onOpenChange(false)
      onSaved()
    } catch (err) {
      showError(`Couldn’t save the ${app.name} server: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setSaving(false)
    }
  }

  const formId = `arr-server-form-${kind}`
  const toggleTag = (id: number) => set('tags', values.tags.includes(id) ? values.tags.filter((t) => t !== id) : [...values.tags, id])

  return (
    <ResponsiveDialog icon={faServer}
      size="md"
      open={open}
      onOpenChange={close}
      title={server ? `Edit ${server.name}` : `Add ${app.name} server`}
      description={`MUM sends approved ${app.item} requests to this server and keeps it searching.`}
      footer={[
        <Button key="test" type="button" variant="outline" className="sm:mr-auto" onClick={() => void test(values)} disabled={testing || saving || keyNeeded || values.url.trim() === ''}>
          {testing ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFlask} />}
          Test connection
        </Button>,
        <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={saving}>
          Cancel
        </Button>,
        <Button key="save" type="submit" form={formId} disabled={!ready || saving}>
          {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}
          {server ? 'Save' : 'Add server'}
        </Button>,
      ]}
    >
      <form id={formId} onSubmit={submit} className="space-y-6">
        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor={`${formId}-name`}>Name</Label>
            <Input id={`${formId}-name`} maxLength={100} value={values.name} onChange={(e) => set('name', e.target.value)} placeholder={app.name} required />
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${formId}-url`}>Address</Label>
            <Input id={`${formId}-url`} type="url" maxLength={512} value={values.url} onChange={(e) => changeConnection('url', e.target.value)} placeholder={kind === 'radarr' ? 'http://192.168.1.10:7878' : 'http://192.168.1.10:8989'} required />
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${formId}-key`}>API key</Label>
            <Input id={`${formId}-key`} type="password" autoComplete="off" maxLength={256} value={values.api_key} onChange={(e) => changeConnection('api_key', e.target.value)}
              placeholder={server && !keyNeeded ? 'Saved; enter a new key to replace it' : `From ${app.name} → Settings → General`} required={keyNeeded} />
            {server && keyNeeded ? <p className="text-xs text-muted-foreground">Enter the API key again for a new address.</p> : null}
          </div>
          {inspection ? <p className="text-sm text-muted-foreground">Connected · {app.name} {inspection.version}</p> : null}
          {testError ? <p className="text-sm text-destructive">{testError}</p> : null}
        </div>

        <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
          <p className="text-xs uppercase tracking-wide text-muted-foreground">When MUM adds a title</p>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>Quality profile</Label>
              <Select value={inspection && values.quality_profile_id ? String(values.quality_profile_id) : undefined} onValueChange={(v) => set('quality_profile_id', Number(v))} disabled={!inspection}>
                <SelectTrigger className="w-full" aria-label="Quality profile"><SelectValue placeholder={inspection ? 'Choose a profile' : 'Test the connection first'} /></SelectTrigger>
                <SelectContent>
                  {inspection?.quality_profiles.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label>Root folder</Label>
              <Select value={inspection && values.root_folder ? values.root_folder : undefined} onValueChange={(v) => set('root_folder', v)} disabled={!inspection}>
                <SelectTrigger className="w-full" aria-label="Root folder"><SelectValue placeholder={inspection ? 'Choose a folder' : 'Test the connection first'} /></SelectTrigger>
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
            ) : (
              <div className="space-y-2">
                <Label>Series type</Label>
                <Select value={values.series_type} onValueChange={(v) => set('series_type', v)}>
                  <SelectTrigger className="w-full" aria-label="Series type"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {SERIES_TYPES.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
                  </SelectContent>
                </Select>
              </div>
            )}
          </div>
          {inspection && inspection.root_folders.length === 0 ? <p className="text-xs text-destructive">{app.name} has no reachable root folder. Add one in {app.name} first.</p> : null}
          <div className="space-y-2">
            <Label>Tags (optional)</Label>
            {!inspection ? (
              <p className="text-sm text-muted-foreground">Test the connection first to load {app.name}’s tags.</p>
            ) : inspection.tags.length === 0 ? (
              <p className="text-sm text-muted-foreground">{app.name} has no tags.</p>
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
          {kind === 'sonarr' ? (
            <SwitchRow id={`${formId}-season-folders`} label="Season folders" hint="Put each season in its own folder." checked={values.season_folders} onChange={(on) => set('season_folders', on)} />
          ) : null}
          <SwitchRow id={`${formId}-search`} label="Search when added" hint={`Ask ${app.name} to search as soon as a title is added.`} checked={values.search_on_add} onChange={(on) => set('search_on_add', on)} />
          <SwitchRow id={`${formId}-tag-requests`} label="Tag requests" hint="Add a tag with the requester’s name to each title MUM adds." checked={values.tag_requests} onChange={(on) => set('tag_requests', on)} />
        </div>

        <div className="space-y-2">
          <Label htmlFor={`${formId}-link`}>Link address (optional)</Label>
          <Input id={`${formId}-link`} type="url" maxLength={512} value={values.link_url} onChange={(e) => set('link_url', e.target.value)} placeholder={`https://${kind}.example.com`} />
          <p className="text-xs text-muted-foreground">Where links to {app.name} go, if people reach it at a different address than MUM does.</p>
        </div>

        <div className="space-y-4">
          <SwitchRow id={`${formId}-4k`} label="4K server" hint={values.is_4k ? `4K ${app.item} requests go here. Standard requests use your other ${app.name} servers.` : `Standard ${app.item} requests can go here.`} checked={values.is_4k} onChange={(on) => set('is_4k', on)} />
          <SwitchRow id={`${formId}-default`} label={values.is_4k ? 'Default 4K server' : 'Default server'} hint={`New ${values.is_4k ? '4K ' : ''}${app.item} requests go here.`} checked={values.is_default || firstOfQuality} onChange={(on) => set('is_default', on)} disabled={firstOfQuality || (server?.is_default && server.is_4k === values.is_4k)} />
          <SwitchRow id={`${formId}-enabled`} label="On" hint="MUM uses this server only while it’s on." checked={values.enabled} onChange={(on) => set('enabled', on)} />
        </div>
      </form>
    </ResponsiveDialog>
  )
}

export default ArrServerDialog
