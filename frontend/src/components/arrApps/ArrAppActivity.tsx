import { useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useStuckDownloads } from '../../hooks/useStuckDownloads'
import { useArrApps } from '../../hooks/useArrApps'
import { useKeepSearching } from '../../hooks/useKeepSearching'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ARR_APPS, arrAppSlug, type ArrApp } from '../../lib/arrApps'
import { STUCK_STATES, describeStuckDownloads, groupByDay, recentStuckActions, stuckShownTitle, type StuckDownloads, type StuckState } from '../../lib/stuckDownloads'
import { KEEP_SEARCHING_STATES, PASS_ICONS, PASS_NAMES, PASS_TINTS, RUN_OUTCOMES, describeKeepSearching, keepSearchingBudgets, searchedTitleCount, splitRunTitle, type KeepSearching } from '../../lib/keepSearching'
import { appLinks } from '../../router/appLinks'
import { Poster } from '../library/LibraryOverview'
import { PosterStatusBadge } from '../discover/StatusBadges'
import { StrikePips, StuckDetails, stuckBadge, type StuckDetailsSubject } from './StuckDetails'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Progress } from '@/components/ui/progress'
import { cn } from '@/lib/utils'

/** Recent actions shown before Show more. */
const RECENT_PAGE = 12

/** Stuck downloads and Keep searching share these states. */
const STATE_BADGES: Record<StuckState, 'success' | 'info' | 'warning' | 'outline'> = {
  scheduled: 'success',
  running: 'info',
  paused: 'warning',
  off: 'outline',
}

const GRID = 'grid grid-cols-[repeat(auto-fill,minmax(9.5rem,1fr))] gap-x-5 gap-y-6'

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/**
 * One Arr app's activity: how Stuck downloads and Keep searching
 * are doing, then what needs attention now, what was removed lately (or would
 * be, in a dry run) and what was searched for lately.
 */
export const ArrAppActivity = ({ app }: { app: ArrApp }) => {
  const { stuck, loading, error } = useStuckDownloads()
  const { apps } = useArrApps()
  const { searches, error: searchError } = useKeepSearching()
  const { formatRelative, formatTimestamp } = useAccountDisplay()
  const [tab, setTab] = useState<'attention' | 'removed' | 'searched'>('attention')
  const [recentShown, setRecentShown] = useState(RECENT_PAGE)

  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (loading) return <div className="grid gap-3 sm:grid-cols-2">{Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)}</div>
  const view = stuck.find((v) => v.app_id === app.id)
  const search = searches.find((s) => s.app_id === app.id)
  const attention = view?.items ?? []
  const failed = attention.filter((i) => i.failed_import)
  const struck = attention.filter((i) => !i.failed_import)
  const recent = view ? recentStuckActions([view]) : []
  // Each day counts all its removals; Show more reveals posters, oldest days last.
  let left = recentShown
  const days = groupByDay(recent, (at) => formatTimestamp(at, 'date')).map((day) => {
    const shown = day.items.slice(0, Math.max(0, left))
    left -= shown.length
    return { ...day, shown }
  }).filter((day) => day.shown.length > 0)
  const runs = [...(search?.runs ?? [])].sort((a, b) => Date.parse(b.finished_at) - Date.parse(a.finished_at))
  const settings = appLinks.arrAppSettings(arrAppSlug(apps, app), 'stuck-downloads')

  return (
    <div className="space-y-8">
      <div className="space-y-3">
        <div className="grid gap-3 sm:grid-cols-2">
          <StuckCard view={view} />
          <KeepSearchingCard app={app} search={search} failed={Boolean(searchError)} formatRelative={formatRelative} formatTime={(at) => formatTimestamp(at, 'time')} />
        </div>
        {view?.enabled && view.dry_run ? (
          <Alert variant="warning">
            <FontAwesomeIcon icon={faTriangleExclamation} />
            <AlertDescription>
              <p>Dry run: nothing is removed. Posters marked Would remove show what it would have removed. <Link {...settings} className="font-medium underline underline-offset-4">Change it in settings</Link></p>
            </AlertDescription>
          </Alert>
        ) : null}
      </div>

      <Tabs value={tab} onValueChange={(next) => setTab(next as typeof tab)} className="space-y-6">
        <TabsList className="max-w-full justify-start overflow-x-auto">
          <TabsTrigger value="attention">Needs attention <span className="text-muted-foreground">{attention.length}</span></TabsTrigger>
          <TabsTrigger value="removed">Removed lately <span className="text-muted-foreground">{recent.length}</span></TabsTrigger>
          <TabsTrigger value="searched">Searched lately <span className="text-muted-foreground">{searchedTitleCount(runs)}</span></TabsTrigger>
        </TabsList>

        <TabsContent value="attention" className="space-y-8">
          {attention.length === 0 ? (
            <Empty>{view?.enabled ? 'Nothing is stuck and no imports failed.' : `Stuck downloads is off for ${app.name}. Turn it on in its settings.`}</Empty>
          ) : (
            <>
              {failed.length ? (
                <PosterGroup title="Failed imports" count={failed.length} note={`Downloaded, but ${app.name} couldn’t import them`}>
                  {failed.map((item, n) => <DetailsPoster key={n} app={app} subject={{ kind: 'item', item, settings: view! }} />)}
                </PosterGroup>
              ) : null}
              {struck.length ? (
                <PosterGroup title="Stuck" count={struck.length} note="No progress at the last checks">
                  {struck.map((item, n) => <DetailsPoster key={n} app={app} subject={{ kind: 'item', item, settings: view! }} />)}
                </PosterGroup>
              ) : null}
            </>
          )}
        </TabsContent>

        <TabsContent value="removed" className="space-y-8">
          {recent.length === 0 ? (
            <Empty>Nothing removed lately.</Empty>
          ) : (
            <>
              {days.map((day) => (
                <PosterGroup key={day.day} title={day.day} count={day.items.length}>
                  {day.shown.map((r, n) => <DetailsPoster key={n} app={app} subject={{ kind: 'removal', removal: r }} />)}
                </PosterGroup>
              ))}
              {recent.length > recentShown ? (
                <div className="flex justify-center">
                  <Button variant="outline" size="sm" onClick={() => setRecentShown((n) => n + 24)}>Show more</Button>
                </div>
              ) : null}
            </>
          )}
        </TabsContent>

        <TabsContent value="searched" className="space-y-4">
          {runs.length === 0 ? (
            <Empty>{search?.enabled ? 'Nothing searched lately.' : `Keep searching is off for ${app.name}. Turn it on in its settings.`}</Empty>
          ) : (
            <ul className="divide-y rounded-xl border bg-surface-raised">
              {runs.map((run, n) => (
                <li key={n} className="space-y-1 px-4 py-3">
                  <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1 text-sm">
                    <span className="font-medium">{RUN_OUTCOMES[run.code]}</span>
                    <span className="text-muted-foreground">{formatRelative(run.finished_at)}</span>
                    {run.missing_searched || run.upgrades_searched ? (
                      <span className="text-muted-foreground">· {[run.missing_searched ? `${run.missing_searched} missing` : '', run.upgrades_searched ? plural(run.upgrades_searched, 'upgrade', 'upgrades') : ''].filter(Boolean).join(', ')}</span>
                    ) : null}
                  </div>
                  {run.titles.length ? (
                    <p className="flex flex-wrap gap-x-3 gap-y-1 text-sm wrap-break-word">
                      {run.titles.map((raw, i) => {
                        const { title, pass } = splitRunTitle(raw)
                        return <span key={i} className="inline-flex items-center gap-1.5"><FontAwesomeIcon icon={PASS_ICONS[pass]} className={cn('text-xs', PASS_TINTS[pass])} title={PASS_NAMES[pass]} />{title}</span>
                      })}
                    </p>
                  ) : run.message ? <p className="text-sm text-muted-foreground">{run.message}</p> : null}
                </li>
              ))}
            </ul>
          )}
        </TabsContent>
      </Tabs>
    </div>
  )
}

/** A status card: what it is, its state, a summary and what each run does. */
const StatusCard = ({ title, state, stateLabel, children }: { title: string; state: StuckState; stateLabel: string; children: ReactNode }) => (
  <section aria-label={title} className="space-y-1 rounded-xl border bg-surface-raised px-4 py-3">
    <div className="flex items-center gap-2">
      <h2 className="font-semibold">{title}</h2>
      <Badge variant={STATE_BADGES[state]} className="ml-auto">{stateLabel}</Badge>
    </div>
    {children}
  </section>
)

/** Stuck downloads: what was wrong at the last check, and what each check does. */
const StuckCard = ({ view }: { view: StuckDownloads | undefined }) => {
  if (!view) return <StatusCard title="Stuck downloads" state="off" stateLabel={STUCK_STATES.off}><p className="text-sm text-muted-foreground">Not set up yet.</p></StatusCard>
  const struck = view.items.filter((i) => !i.failed_import).length
  const failed = view.items.filter((i) => i.failed_import).length
  const healthy = struck === 0 && failed === 0
  const summary = healthy
    ? 'Nothing stuck · no failed imports'
    : [struck ? `${struck} stuck` : '', failed ? plural(failed, 'failed import', 'failed imports') : ''].filter(Boolean).join(' · ') + (view.state === 'off' ? ' at the last check' : '')
  return (
    <StatusCard title="Stuck downloads" state={view.state} stateLabel={STUCK_STATES[view.state]}>
      <p className={cn('text-sm', healthy ? 'text-muted-foreground' : 'text-status-warning')}>
        <FontAwesomeIcon icon={healthy ? faCircleCheck : faTriangleExclamation} className={cn('mr-1.5', healthy && 'text-status-success')} />
        {summary}
      </p>
      {view.enabled ? <p className="text-xs text-muted-foreground">{describeStuckDownloads(view)}</p> : null}
    </StatusCard>
  )
}

/** Keep searching: how much it searched in the last day, and when it runs. */
const KeepSearchingCard = ({ app, search, failed, formatRelative, formatTime }: {
  app: ArrApp; search: KeepSearching | undefined; failed: boolean; formatRelative: (at: string) => string; formatTime: (at: string) => string
}) => {
  if (!search) return <StatusCard title="Keep searching" state="off" stateLabel={KEEP_SEARCHING_STATES.off}><p className="text-sm text-muted-foreground">{failed ? 'Couldn’t load Keep searching.' : 'Not set up yet.'}</p></StatusCard>
  const when = [
    search.last_finished_at ? `Last run ${formatRelative(search.last_finished_at)}` : 'Not run yet',
    search.state === 'scheduled' && search.next_run_at ? `next at ${formatTime(search.next_run_at)}` : '',
  ].filter(Boolean).join(' · ')
  return (
    <StatusCard title="Keep searching" state={search.state} stateLabel={KEEP_SEARCHING_STATES[search.state]}>
      <p className="text-sm">{plural(search.searches_24h, 'search', 'searches')} in the last day</p>
      <p className="text-xs text-muted-foreground">{search.enabled ? `${when} · ${describeKeepSearching(app.kind, search)}` : when}</p>
      {keepSearchingBudgets(search).map((b) => (
        <div key={b.pass} className="space-y-1">
          <div className="flex justify-between gap-2 text-xs text-muted-foreground"><span>{b.label} this hour</span><span>{b.used} of {b.cap}</span></div>
          <Progress value={Math.min(100, (b.used / b.cap) * 100)} aria-label={`${b.label} searches this hour: ${b.used} of ${b.cap}`} />
        </div>
      ))}
    </StatusCard>
  )
}

/** A titled group of posters, such as one problem or one day. */
const PosterGroup = ({ title, count, note, children }: { title: string; count: number; note?: string; children: ReactNode }) => (
  <section className="space-y-4">
    <div className="flex flex-wrap items-baseline gap-x-2">
      <h3 className="text-base font-semibold">{title}</h3>
      <span className="text-sm text-muted-foreground">{count}</span>
      {note ? <span className="text-sm text-muted-foreground">· {note}</span> : null}
    </div>
    <ul className={GRID}>{children}</ul>
  </section>
)

/**
 * A poster with its status and title; the whole card opens the details. A
 * download that counts toward removal shows its checks in a row under the
 * poster, so nothing covers the artwork.
 */
const DetailsPoster = ({ app, subject }: { app: ArrApp; subject: StuckDetailsSubject }) => {
  const [open, setOpen] = useState(false)
  const media = subject.kind === 'item' ? subject.item : subject.removal
  const { name, detail } = stuckShownTitle(media)
  const badge = stuckBadge(subject)
  return (
    <li>
      <button type="button" className="group w-full space-y-2.5 rounded-lg text-left outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={() => setOpen(true)}>
        <div className="relative overflow-hidden rounded-lg shadow-md ring-1 ring-border transition-all duration-300 group-hover:scale-105 group-hover:shadow-xl group-hover:ring-foreground/30">
          <Poster url={media.poster_url} title={name} className={cn(ARR_APPS[app.kind].art, 'w-full')} />
          <PosterStatusBadge className="absolute top-2 left-2" tone={badge.tone}>{badge.label}</PosterStatusBadge>
        </div>
        {subject.kind === 'item' && (!subject.item.failed_import || subject.settings.remove_failed_imports)
          ? <StrikePips strikes={subject.item.strikes} of={subject.settings.strikes} />
          : null}
        <p className="font-medium leading-snug wrap-break-word">{name}{detail ? <span className="font-normal text-muted-foreground"> ({detail})</span> : null}</p>
      </button>
      <StuckDetails app={app} subject={subject} open={open} onOpenChange={setOpen} />
    </li>
  )
}

const Empty = ({ children }: { children: ReactNode }) => (
  <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{children}</div>
)

export default ArrAppActivity
