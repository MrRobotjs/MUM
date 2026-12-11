import { useEffect, useRef, useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useArrServers } from '../../hooks/useArrServers'
import { useRefreshRequests } from '../../hooks/useRequests'
import { ARR_APPS, inspectArrServer, type ArrInspection, type ArrServer } from '../../lib/arrServers'
import { formatBytes } from '../../lib/plexResources'
import { approvalServers, approvalStart, approveRequest, type ApprovalOptions, type ReviewRequest } from '../../lib/requestReview'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

const serverLabel = (s: ArrServer) => (s.is_default ? `${s.name} · ${s.is_4k ? '4K default' : 'Default'}` : s.name)

/**
 * Approve with options: send a request to another server of its kind and
 * quality, with another quality profile, root folder or tags. The choices
 * start from the server's own settings and load from the server itself.
 */
export const ApproveRequestDialog = ({ request, onOpenChange }: { request: ReviewRequest | null; onOpenChange: (open: boolean) => void }) => {
  const { servers: all } = useArrServers()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [options, setOptions] = useState<ApprovalOptions | null>(null)
  const [inspection, setInspection] = useState<ArrInspection | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const run = useRef(0)

  const servers = request ? approvalServers(all, request) : []
  const kind = request?.media_type === 'tv' ? 'sonarr' : 'radarr'
  const app = ARR_APPS[kind]
  const server = servers.find((s) => s.id === options?.server_id)

  const load = async (next: ArrServer) => {
    const id = ++run.current
    setOptions({ server_id: next.id, quality_profile_id: null, root_folder: '', tags: [] })
    setInspection(null)
    setLoadError(null)
    try {
      const result = await inspectArrServer(next)
      if (id !== run.current) return
      setInspection(result)
      setOptions(approvalStart(next, result, request?.options))
    } catch (e) {
      if (id === run.current) setLoadError((e as Error).message)
    }
  }

  // Each opening starts from the server chosen with the request, or the default.
  const first = servers.find((s) => s.id === request?.options?.server_id) ?? servers[0]
  useEffect(() => {
    if (!request) return
    setOptions(null)
    setInspection(null)
    setLoadError(null)
    if (first) void load(first)
    return () => {
      run.current++
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [request?.id, first?.id])

  const set = <K extends keyof ApprovalOptions>(key: K, value: ApprovalOptions[K]) => setOptions((current) => (current ? { ...current, [key]: value } : current))
  const toggleTag = (id: number) => options && set('tags', options.tags.includes(id) ? options.tags.filter((t) => t !== id) : [...options.tags, id])
  const ready = Boolean(inspection && options && options.quality_profile_id !== null && options.root_folder !== '')

  const approve = async () => {
    if (!request || !options) return
    setBusy(true)
    try {
      await approveRequest(request, options)
      success(`${request.title} approved.`)
      onOpenChange(false)
      await refresh()
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const quality = request?.is_4k ? '4K' : 'standard'
  return (
    <ResponsiveDialog open={request !== null} onOpenChange={onOpenChange} size="md"
      title={request ? `Approve ${request.title}${request.is_4k ? ' in 4K' : ''}?` : 'Approve'}
      description={request ? `Requested by ${request.requested_by.name || 'someone'}${request.is_4k ? ' · 4K' : ''}` : undefined}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>Cancel</Button>
          <Button className="bg-green-600 text-white hover:bg-green-700" onClick={() => void approve()} disabled={!ready || busy}>
            {busy ? <Spinner className="size-4" /> : null}Approve
          </Button>
        </>
      }>
      {servers.length === 0 ? (
        <p className="text-sm text-muted-foreground">There’s no {quality} {app.name} server on to send this request to.</p>
      ) : (
        <div className="space-y-4">
          <div className="space-y-2">
            <Label>Server</Label>
            <Select value={options ? String(options.server_id) : undefined} onValueChange={(v) => { const next = servers.find((s) => s.id === Number(v)); if (next) void load(next) }}>
              <SelectTrigger className="w-full" aria-label="Server"><SelectValue /></SelectTrigger>
              <SelectContent>{servers.map((s) => <SelectItem key={s.id} value={String(s.id)}>{serverLabel(s)}</SelectItem>)}</SelectContent>
            </Select>
          </div>
          {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>Quality profile</Label>
              <Select value={inspection && options?.quality_profile_id ? String(options.quality_profile_id) : undefined} onValueChange={(v) => set('quality_profile_id', Number(v))} disabled={!inspection}>
                <SelectTrigger className="w-full" aria-label="Quality profile"><SelectValue placeholder={inspection ? 'Choose a profile' : `Loading from ${server?.name ?? app.name}`} /></SelectTrigger>
                <SelectContent>{inspection?.quality_profiles.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name}</SelectItem>)}</SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label>Root folder</Label>
              <Select value={inspection && options?.root_folder ? options.root_folder : undefined} onValueChange={(v) => set('root_folder', v)} disabled={!inspection}>
                <SelectTrigger className="w-full" aria-label="Root folder"><SelectValue placeholder={inspection ? 'Choose a folder' : `Loading from ${server?.name ?? app.name}`} /></SelectTrigger>
                <SelectContent>{inspection?.root_folders.map((f) => <SelectItem key={f.path} value={f.path}>{f.path} ({formatBytes(f.free_space)} free)</SelectItem>)}</SelectContent>
              </Select>
            </div>
          </div>
          <div className="space-y-2">
            <Label>Tags (optional)</Label>
            {!inspection ? null : inspection.tags.length === 0 ? (
              <p className="text-sm text-muted-foreground">{server?.name ?? app.name} has no tags.</p>
            ) : (
              <div className="flex flex-wrap gap-x-4 gap-y-2">
                {inspection.tags.map((t) => (
                  <Label key={t.id} className="flex cursor-pointer items-center gap-2 font-normal">
                    <Checkbox checked={options?.tags.includes(t.id) ?? false} onCheckedChange={() => toggleTag(t.id)} disabled={!options?.tags.includes(t.id) && (options?.tags.length ?? 0) >= 20} />
                    {t.label}
                  </Label>
                ))}
              </div>
            )}
          </div>
          <p className="text-xs text-muted-foreground">
            These start from the server’s own settings. Only {quality} {app.name} servers are listed{request?.is_4k ? ': 4K requests go to 4K servers only' : ''}.
          </p>
        </div>
      )}
    </ResponsiveDialog>
  )
}
