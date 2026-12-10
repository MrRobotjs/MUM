import { useArrServers } from '../../hooks/useArrServers'
import { useStuckDownloads } from '../../hooks/useStuckDownloads'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ARR_APPS } from '../../lib/arrServers'
import { STUCK_OUTCOMES, STUCK_REASONS, STUCK_STATES } from '../../lib/stuckDownloads'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'

/**
 * Stuck downloads on every Radarr and Sonarr server: downloads with strikes,
 * failed imports, and what was removed (or would be, in a dry run) lately.
 */
export const StuckDownloadsList = () => {
  const { servers, error: serversError } = useArrServers()
  const { stuck, loading, error } = useStuckDownloads()
  const { formatRelative } = useAccountDisplay()

  if (error || serversError) return <Alert variant="destructive"><AlertDescription>{((error ?? serversError) as Error).message}</AlertDescription></Alert>
  if (loading) return <div className="space-y-3">{Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  const shown = stuck.filter((s) => s.enabled || s.items.length || s.removals.length)
  if (shown.length === 0) {
    return <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">Stuck downloads is off on every server. Turn it on in Settings → Discover → Radarr or Sonarr.</div>
  }
  return (
    <div className="space-y-4">
      {shown.map((view) => {
        const server = servers.find((s) => s.id === view.server_id)
        const struck = view.items.filter((i) => !i.failed_import)
        const failed = view.items.filter((i) => i.failed_import)
        return (
          <section key={view.server_id} className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
            <div className="flex items-start justify-between gap-4">
              <div className="min-w-0">
                <h3 className="truncate font-semibold">{server?.name ?? `Server ${view.server_id}`}</h3>
                <p className="text-sm text-muted-foreground">{server ? ARR_APPS[server.kind].name : ''}{view.enabled && view.dry_run ? ' · dry run, nothing is removed' : ''}</p>
              </div>
              <span className="shrink-0 text-sm text-muted-foreground">{STUCK_STATES[view.state]}</span>
            </div>
            <Group title="Stuck now" empty="Nothing is stuck.">
              {struck.map((i, n) => <Line key={n} title={i.title} detail={`${i.strikes} of ${view.strikes} strike${view.strikes === 1 ? '' : 's'}`} />)}
            </Group>
            <Group title="Failed imports" empty="No failed imports.">
              {failed.map((i, n) => <Line key={n} title={i.title} detail={view.remove_failed_imports ? `${i.strikes} of ${view.strikes} strike${view.strikes === 1 ? '' : 's'}` : 'Listed only'} />)}
            </Group>
            <Group title="Lately" empty="Nothing removed lately.">
              {view.removals.map((r, n) => <Line key={n} title={r.title} detail={`${STUCK_OUTCOMES[r.outcome]} · ${STUCK_REASONS[r.reason]} · ${formatRelative(r.occurred_at)}`} />)}
            </Group>
          </section>
        )
      })}
    </div>
  )
}

const Group = ({ title, empty, children }: { title: string; empty: string; children: React.ReactNode[] }) => (
  <div className="space-y-2">
    <p className="text-xs uppercase tracking-wide text-muted-foreground">{title}</p>
    {children.length ? <ul className="space-y-1 text-sm">{children}</ul> : <p className="text-sm text-muted-foreground">{empty}</p>}
  </div>
)

const Line = ({ title, detail }: { title: string; detail: string }) => (
  <li className="flex flex-wrap items-baseline justify-between gap-x-4">
    <span className="min-w-0 wrap-break-word">{title}</span>
    <span className="text-xs text-muted-foreground">{detail}</span>
  </li>
)

export default StuckDownloadsList
