import { useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { useRequestOptions } from '../../hooks/useRequestOptions'
import { ARR_APPS } from '../../lib/arrServers'
import { formatBytes } from '../../lib/plexResources'
import { approvalStart, approveRequest, type ApprovalOptions, type ReviewRequest } from '../../lib/requestReview'
import type { RequestServerChoice } from '../../lib/requests'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { faCircleCheck } from '@fortawesome/free-solid-svg-icons'

const serverLabel = (s: RequestServerChoice, fourK: boolean) => (s.is_default ? `${s.name} · ${fourK ? '4K default' : 'Default'}` : s.name)

/**
 * Approve with options: send a request to another server of its kind and
 * quality, with another quality profile, root folder or tags. The choices
 * start from the requester's choice or the server's own settings; the servers
 * and what they offer come from the request server list, which leaves out
 * servers that can't be reached.
 */
export const ApproveRequestDialog = ({ request, onOpenChange }: { request: ReviewRequest | null; onOpenChange: (open: boolean) => void }) => {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const { data: servers, error: loadError, isLoading } = useRequestOptions(request?.media_type ?? 'movie', request?.is_4k ?? false, request !== null)
  // What was picked, and for which request: each opening starts from the
  // server chosen with the request, or the default.
  const [picked, setPicked] = useState<{ request: number; options: ApprovalOptions } | null>(null)
  const chosen = picked && picked.request === request?.id ? picked.options : null
  const setChosen = (options: ApprovalOptions) => { if (request) setPicked({ request: request.id, options }) }
  const [busy, setBusy] = useState(false)

  const first = servers?.find((s) => s.id === request?.options?.server_id) ?? servers?.[0]
  const options = chosen ?? (first ? approvalStart(first, request?.options) : null)
  const server = servers?.find((s) => s.id === options?.server_id)
  const app = ARR_APPS[request?.media_type === 'tv' ? 'sonarr' : 'radarr']

  const set = <K extends keyof ApprovalOptions>(key: K, value: ApprovalOptions[K]) => options && setChosen({ ...options, [key]: value })
  const toggleTag = (id: number) => options && set('tags', options.tags.includes(id) ? options.tags.filter((t) => t !== id) : [...options.tags, id])
  const ready = Boolean(server && options && options.quality_profile_id !== null && options.root_folder !== '')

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
    <ResponsiveDialog icon={faCircleCheck} open={request !== null} onOpenChange={onOpenChange} size="md"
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
      {isLoading ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading {app.name} servers</p>
      ) : loadError ? (
        <p className="text-sm text-destructive">{(loadError as Error).message}</p>
      ) : !servers || !server || !options ? (
        <p className="text-sm text-muted-foreground">There’s no {quality} {app.name} server on that can be reached to send this request to.</p>
      ) : (
        <div className="space-y-4">
          <div className="space-y-2">
            <Label>Server</Label>
            <Select value={String(server.id)} onValueChange={(v) => { const next = servers.find((s) => s.id === Number(v)); if (next) setChosen(approvalStart(next, request?.options)) }}>
              <SelectTrigger className="w-full" aria-label="Server"><SelectValue /></SelectTrigger>
              <SelectContent>{servers.map((s) => <SelectItem key={s.id} value={String(s.id)}>{serverLabel(s, Boolean(request?.is_4k))}</SelectItem>)}</SelectContent>
            </Select>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>Quality profile</Label>
              <Select value={options.quality_profile_id ? String(options.quality_profile_id) : undefined} onValueChange={(v) => set('quality_profile_id', Number(v))}>
                <SelectTrigger className="w-full" aria-label="Quality profile"><SelectValue placeholder="Choose a profile" /></SelectTrigger>
                <SelectContent>{server.quality_profiles.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name}</SelectItem>)}</SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label>Root folder</Label>
              <Select value={options.root_folder || undefined} onValueChange={(v) => set('root_folder', v)}>
                <SelectTrigger className="w-full" aria-label="Root folder"><SelectValue placeholder="Choose a folder" /></SelectTrigger>
                <SelectContent>{server.root_folders.map((f) => <SelectItem key={f.path} value={f.path}>{f.path} ({formatBytes(f.free_space)} free)</SelectItem>)}</SelectContent>
              </Select>
            </div>
          </div>
          <div className="space-y-2">
            <Label>Tags (optional)</Label>
            {server.tags.length === 0 ? (
              <p className="text-sm text-muted-foreground">{server.name} has no tags.</p>
            ) : (
              <div className="flex flex-wrap gap-x-4 gap-y-2">
                {server.tags.map((t) => (
                  <Label key={t.id} className="flex cursor-pointer items-center gap-2 font-normal">
                    <Checkbox checked={options.tags.includes(t.id)} onCheckedChange={() => toggleTag(t.id)} disabled={!options.tags.includes(t.id) && options.tags.length >= 20} />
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
