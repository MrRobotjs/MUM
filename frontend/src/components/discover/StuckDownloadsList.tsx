import { useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faGear, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useArrServers } from '../../hooks/useArrServers'
import { useStuckDownloads } from '../../hooks/useStuckDownloads'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ARR_APPS, type ArrServer } from '../../lib/arrServers'
import { STUCK_OUTCOMES, STUCK_REASONS, STUCK_STATES, recentStuckActions, stuckShownTitle, type StuckDownloads, type StuckItem, type StuckState } from '../../lib/stuckDownloads'
import { ArrIcon } from './RequestServers'
import { Poster } from '../library/LibraryOverview'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

/** Recent actions shown before Show more. */
const RECENT_PAGE = 12

const STATE_BADGES: Record<StuckState, 'success' | 'info' | 'warning' | 'outline'> = {
  scheduled: 'success',
  running: 'info',
  paused: 'warning',
  off: 'outline',
}

const GRID = 'grid grid-cols-[repeat(auto-fill,minmax(9.5rem,1fr))] gap-x-5 gap-y-6'

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/**
 * Stuck downloads on every Radarr and Sonarr server: one status chip per
 * server, then what needs attention right now and what was removed (or would
 * be, in a dry run) lately, as posters, filtered by server.
 */
export const StuckDownloadsList = () => {
  const { servers, error: serversError } = useArrServers()
  const { stuck, loading, error } = useStuckDownloads()
  const { formatRelative } = useAccountDisplay()
  const [tab, setTab] = useState<'attention' | 'removed'>('attention')
  const [server, setServer] = useState<number | null>(null)
  const [recentShown, setRecentShown] = useState(RECENT_PAGE)

  if (error || serversError) return <Alert variant="destructive"><AlertDescription>{((error ?? serversError) as Error).message}</AlertDescription></Alert>
  if (loading) return <div className="space-y-3">{Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  const shown = stuck.filter((s) => s.enabled || s.items.length || s.removals.length)
  if (shown.length === 0) {
    return <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">Stuck downloads is off on every server. Turn it on in Settings → Discover → Radarr or Sonarr.</div>
  }
  const serverOf = (id: number) => servers.find((s) => s.id === id)
  const serverName = (id: number) => serverOf(id)?.name ?? `Server ${id}`
  const picked = shown.filter((v) => server === null || v.server_id === server)
  const attention = picked.flatMap((view) => view.items.map((item) => ({ item, view })))
  const recent = recentStuckActions(picked)

  return (
    <div className="space-y-8">
      <section aria-label="Servers" className="grid grid-cols-[repeat(auto-fill,minmax(min(24rem,100%),1fr))] gap-3">
        {shown.map((view) => <ServerChip key={view.server_id} view={view} server={serverOf(view.server_id)} />)}
      </section>

      <Tabs value={tab} onValueChange={(next) => setTab(next as typeof tab)} className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <TabsList className="max-w-full justify-start overflow-x-auto">
            <TabsTrigger value="attention">Needs attention <span className="text-muted-foreground">{attention.length}</span></TabsTrigger>
            <TabsTrigger value="removed">Removed lately <span className="text-muted-foreground">{recent.length}</span></TabsTrigger>
          </TabsList>
          {shown.length > 1 ? (
            <div className="flex flex-wrap gap-2" role="group" aria-label="Server">
              <FilterButton on={server === null} onClick={() => setServer(null)}>All servers</FilterButton>
              {shown.map((v) => <FilterButton key={v.server_id} on={server === v.server_id} onClick={() => setServer(v.server_id)}>{serverName(v.server_id)}</FilterButton>)}
            </div>
          ) : null}
        </div>

        <TabsContent value="attention" className="space-y-4">
          {attention.length === 0 ? (
            <Empty>Nothing is stuck and no imports failed.</Empty>
          ) : (
            <ul className={GRID}>
              {attention.map(({ item, view }, n) => (
                <AttentionPoster key={n} item={item} view={view} server={serverName(view.server_id)} />
              ))}
            </ul>
          )}
        </TabsContent>

        <TabsContent value="removed" className="space-y-4">
          {recent.length === 0 ? (
            <Empty>Nothing removed lately.</Empty>
          ) : (
            <>
              <ul className={GRID}>
                {recent.slice(0, recentShown).map((r, n) => {
                  const { name, detail } = stuckShownTitle(r)
                  return (
                    <li key={n} className="space-y-2.5">
                      <div className="relative">
                        <Poster url={r.poster_url} title={name} className="aspect-2/3 w-full rounded-lg shadow-md" />
                        <PosterBadge tone={r.outcome === 'removed' ? 'info' : r.outcome === 'failed' || r.outcome === 'unconfirmed' ? 'error' : 'warning'}>{STUCK_OUTCOMES[r.outcome]}</PosterBadge>
                      </div>
                      <PosterCaption name={name} detail={detail} release={r.title}
                        line={`${STUCK_REASONS[r.reason]} · ${formatRelative(r.occurred_at)}${shown.length > 1 ? ` · ${serverName(r.server_id)}` : ''}`} />
                    </li>
                  )
                })}
              </ul>
              {recent.length > recentShown ? (
                <div className="flex justify-center">
                  <Button variant="outline" size="sm" onClick={() => setRecentShown((n) => n + 24)}>Show more</Button>
                </div>
              ) : null}
            </>
          )}
        </TabsContent>
      </Tabs>
    </div>
  )
}

/** One server: its app, whether it's a dry run, what's wrong at its last check and its state. */
const ServerChip = ({ view, server }: { view: StuckDownloads; server: ArrServer | undefined }) => {
  const struck = view.items.filter((i) => !i.failed_import).length
  const failed = view.items.filter((i) => i.failed_import).length
  const healthy = struck === 0 && failed === 0
  const summary = healthy
    ? 'Nothing stuck · no failed imports'
    : [struck ? `${struck} stuck` : '', failed ? plural(failed, 'failed import', 'failed imports') : ''].filter(Boolean).join(' · ') + (view.state === 'off' ? ' at the last check' : '')
  return (
    <div className="flex items-center gap-3 rounded-xl border bg-surface-raised px-4 py-3">
      {server ? <ArrIcon kind={server.kind} /> : null}
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="truncate font-semibold">{server?.name ?? `Server ${view.server_id}`}</span>
          {server ? <span className="text-sm text-muted-foreground">{ARR_APPS[server.kind].name}</span> : null}
          {view.enabled && view.dry_run ? <Badge variant="warning" title="Lists what would be removed; nothing is removed">Dry run</Badge> : null}
        </div>
        <p className={cn('text-sm', healthy ? 'text-muted-foreground' : 'text-status-warning')}>
          <FontAwesomeIcon icon={healthy ? faCircleCheck : faTriangleExclamation} className={cn('mr-1.5', healthy && 'text-status-success')} />
          {summary}
        </p>
      </div>
      <Badge variant={STATE_BADGES[view.state]}>{STUCK_STATES[view.state]}</Badge>
      {server ? (
        <Button variant="ghost" size="icon" asChild>
          <Link to="/admin/settings/discover/$kind" params={{ kind: server.kind }} aria-label={`${server.name} settings`}><FontAwesomeIcon icon={faGear} /></Link>
        </Button>
      ) : null}
    </div>
  )
}

/** A download that is stuck or failed to import, with how close it is to removal. */
const AttentionPoster = ({ item, view, server }: { item: StuckItem; view: StuckDownloads; server: string }) => {
  const { name, detail } = stuckShownTitle(item)
  const counted = !item.failed_import || view.remove_failed_imports
  return (
    <li className="space-y-2.5">
      <div className="relative overflow-hidden rounded-lg shadow-md">
        <Poster url={item.poster_url} title={name} className="aspect-2/3 w-full" />
        <PosterBadge tone={item.failed_import ? 'error' : 'warning'}>{item.failed_import ? 'Import failed' : 'Stuck'}</PosterBadge>
        <div className="absolute inset-x-0 bottom-0 flex items-center gap-2 bg-background/85 px-3 py-2">
          {counted ? (
            <>
              <div className="flex flex-1 gap-0.5" aria-hidden="true">
                {Array.from({ length: view.strikes }, (_, i) => <div key={i} className={cn('h-1 flex-1 rounded-full', i < item.strikes ? 'bg-status-warning' : 'bg-muted')} />)}
              </div>
              <span className="text-xs whitespace-nowrap">{item.strikes} of {view.strikes}</span>
            </>
          ) : <span className="text-xs">Listed only</span>}
        </div>
      </div>
      <PosterCaption name={name} detail={detail} release={item.title} line={server} />
    </li>
  )
}

/** The title and year or episode, then one line of detail; the release name on hover. */
const PosterCaption = ({ name, detail, release, line }: { name: string; detail: string; release: string; line: string }) => (
  <div title={release}>
    <p className="font-medium leading-snug wrap-break-word">{name}{detail ? <span className="font-normal text-muted-foreground"> ({detail})</span> : null}</p>
    <p className="text-xs text-muted-foreground">{line}</p>
  </div>
)

const FilterButton = ({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) => (
  <Button type="button" size="sm" variant="outline" aria-pressed={on} onClick={onClick} className={cn('rounded-full', on && 'border-primary text-foreground')}>{children}</Button>
)

const Empty = ({ children }: { children: React.ReactNode }) => (
  <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{children}</div>
)

export default StuckDownloadsList

// Badges laid over a poster are solid so the artwork can't show through;
// each fill keeps white text above 4.5:1 contrast in both themes.
const POSTER_BADGE_TONES = {
  warning: 'bg-amber-700',
  error: 'bg-red-700',
  info: 'bg-blue-700',
} as const

function PosterBadge({ tone, children }: { tone: keyof typeof POSTER_BADGE_TONES; children: ReactNode }) {
  return <Badge className={cn('absolute top-2 left-2 rounded-md border-transparent text-white shadow-sm', POSTER_BADGE_TONES[tone])}>{children}</Badge>
}
