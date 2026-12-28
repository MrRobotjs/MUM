import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronRight, faGear, faTrashCan } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ArrAppFrame } from '../components/arrApps/ArrAppFrame'
import { ArrAppHelp } from '../components/arrApps/ArrAppHelp'
import { ActivityRow, Budgets, Facts, Figures, Nothing, RowList, RunButton, Section, SettingsButton } from '../components/arrApps/ArrAppParts'
import { ArrAppStatusLine } from '../components/arrApps/ArrAppStatusLine'
import { ArrMark } from '../components/arrApps/ArrMark'
import { AttentionRow } from '../components/arrApps/StuckDownloadRows'
import { useAuth } from '../contexts/AuthContext'
import { useSearchHistory, useStuckRemovals } from '../hooks/useArrAppHistory'
import { useArrAppsOverview } from '../hooks/useArrAppsOverview'
import { useArrAppSummaries } from '../hooks/useArrAppSummaries'
import { useKeepSearching } from '../hooks/useKeepSearching'
import { useNow } from '../hooks/useNow'
import { useStuckDownloads } from '../hooks/useStuckDownloads'
import { groupAttention, latestActivity, splitEpisode } from '../lib/arrAppHistory'
import type { ArrApp } from '../lib/arrApps'
import { arrAppSettingsTabs } from '../lib/arrAppSettings'
import { ELIGIBLE_TEXT, overviewCount, overviewFooter, sinceText } from '../lib/arrAppsOverview'
import { KEEP_SEARCHING_STATES, PASS_ICONS, PASS_NAMES, PASS_TINTS, keepSearchingBudgets, nextRunText, type SearchedFrom } from '../lib/keepSearching'
import { STUCK_STATES, removalReason, stuckFacts, stuckFigures, stuckShownTitle, type StuckState } from '../lib/stuckDownloads'
import { appLinks, type ArrAppSettingsTab } from '../router/appLinks'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'

const STATE_BADGES: Record<StuckState, 'success' | 'info' | 'warning' | 'secondary'> = { scheduled: 'success', running: 'info', paused: 'warning', off: 'secondary' }

const SEARCHED_NOTES: Record<SearchedFrom, string> = {
  missing: 'Searched, missing', cutoff: 'Searched, below cutoff', upgrade: 'Searched, better quality', request: 'Searched for a request',
}

/** An Arr app's Overview: how its two jobs are doing, what needs attention and what happened lately. */
export const ArrAppPage = () => (
  <ArrAppFrame>
    {(app, slug) => (
      <>
        <PageHeader title={app.name} icon={<ArrMark kind={app.kind} className="size-9" />} description={<ArrAppStatusLine app={app} />}
          actions={<><ArrAppHelp app={app} /><SettingsButton app={app} slug={slug} /></>} />
        <div className="grid gap-4 lg:grid-cols-2">
          <KeepSearchingCard app={app} slug={slug} />
          <StuckDownloadsCard app={app} slug={slug} />
        </div>
        <NeedsAttention app={app} slug={slug} />
        <LatestActivity app={app} />
      </>
    )}
  </ArrAppFrame>
)

/** One of the app's jobs: its state, three figures, how it's set up and when it runs. */
const JobCard = ({ title, link, state, stateLabel, figures, children, next, last, action }: {
  title: string; link: { to: string; params: { appId: string } }; state: StuckState; stateLabel: string; figures: { label: string; value: string; tint?: string }[]; children: ReactNode; next: string; last: string; action: ReactNode
}) => (
  <Card>
    <CardContent className="flex h-full flex-col gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-lg font-semibold"><Link {...link} className="inline-flex items-center gap-2.5 hover:underline">{title}<FontAwesomeIcon icon={faChevronRight} className="text-xs text-muted-foreground" /></Link></h2>
        <Badge variant={STATE_BADGES[state]}>{state === 'paused' ? 'Paused' : stateLabel}</Badge>
      </div>
      <Figures figures={figures} />
      <div className="flex flex-1 flex-col justify-center rounded-lg border p-3">{children}</div>
      <div className="flex items-center justify-between gap-3 border-t pt-3.5">
        <div className="min-w-0">
          <p className="text-sm tabular-nums">{next}</p>
          <p className="text-xs text-muted-foreground">{last}</p>
        </div>
        {action}
      </div>
    </CardContent>
  </Card>
)

const Idle = ({ children }: { children: ReactNode }) => <p className="text-center text-sm text-muted-foreground italic">{children}</p>

const SetUp = ({ slug, tab }: { slug: string; tab: ArrAppSettingsTab }) => {
  const { hasPermission } = useAuth()
  if (!arrAppSettingsTabs(hasPermission).includes(tab)) return null
  return <Button variant="outline" size="sm" asChild><Link {...appLinks.arrAppSettings(slug, tab)}><FontAwesomeIcon icon={faGear} />Set up</Link></Button>
}

const KeepSearchingCard = ({ app, slug }: { app: ArrApp; slug: string }) => {
  const { overview, error, refresh } = useArrAppsOverview()
  const { searches } = useKeepSearching()
  const row = overview?.apps.find((a) => a.app_id === app.id)
  const search = searches.find((s) => s.app_id === app.id)
  const now = useNow(row?.enabled === true && row.next_run_at !== null)
  if (error) return <Section title="Keep searching"><Nothing>Couldn’t load Keep searching.</Nothing></Section>
  if (!row || !search) return <Skeleton className="h-80 rounded-xl" />
  const { next, last } = overviewFooter(row, now)
  const budgets = keepSearchingBudgets(search)
  const on = search.state === 'scheduled' || search.state === 'running'
  return (
    <JobCard title="Keep searching" link={appLinks.arrAppKeepSearching(slug)} state={search.state} stateLabel={KEEP_SEARCHING_STATES[search.state]}
      figures={[
        { label: 'Wanted', value: overviewCount(row.wanted), tint: on ? undefined : 'text-muted-foreground' },
        { label: 'Eligible', value: overviewCount(row.eligible), tint: on ? ELIGIBLE_TEXT : 'text-muted-foreground' },
        { label: 'Searched (24h)', value: overviewCount(row.searched), tint: on ? 'text-primary' : 'text-muted-foreground' },
      ]}
      next={next} last={!row.enabled && !row.last_search_at ? 'Turn it on to search for missing titles' : last}
      action={row.enabled ? <RunButton app={app} job="search" size="sm" disabled={!on || row.running} onStarted={refresh} /> : <SetUp slug={slug} tab="keep-searching" />}>
      {!on ? <Idle>Nothing is searched.</Idle> : budgets.length ? <Budgets budgets={budgets} suffix=" this hour" /> : <Idle>No hourly limit.</Idle>}
    </JobCard>
  )
}

const StuckDownloadsCard = ({ app, slug }: { app: ArrApp; slug: string }) => {
  const { stuck, error, refresh } = useStuckDownloads()
  const { data: summaries } = useArrAppSummaries()
  const view = stuck.find((v) => v.app_id === app.id)
  const summary = summaries?.find((s) => s.app_id === app.id)?.stuck_downloads
  const now = useNow(view?.state === 'scheduled' && view.next_run_at !== null)
  if (error) return <Section title="Stuck downloads"><Nothing>Couldn’t load Stuck downloads.</Nothing></Section>
  if (!view) return <Skeleton className="h-80 rounded-xl" />
  const on = view.state === 'scheduled' || view.state === 'running'
  return (
    <JobCard title="Stuck downloads" link={appLinks.arrAppStuckDownloads(slug)} state={view.state} stateLabel={STUCK_STATES[view.state]}
      figures={stuckFigures(summary, view.dry_run)}
      next={view.state === 'off' ? 'Off' : view.state === 'scheduled' ? nextRunText(view.next_run_at, now, 'check') : STUCK_STATES[view.state]}
      last={view.last_finished_at ? `Last check ${sinceText(view.last_finished_at, now)}` : view.enabled ? 'Not checked yet' : 'Turn it on to find downloads that stop'}
      action={view.enabled ? <RunButton app={app} job="check" size="sm" disabled={view.state !== 'scheduled'} onStarted={refresh} /> : <SetUp slug={slug} tab="stuck-downloads" />}>
      {on ? <Facts facts={stuckFacts(view)} /> : <Idle>Nothing is checked.</Idle>}
    </JobCard>
  )
}

/** The most urgent downloads; nothing when all is well or nothing is checked. */
const NeedsAttention = ({ app, slug }: { app: ArrApp; slug: string }) => {
  const { stuck } = useStuckDownloads()
  const view = stuck.find((v) => v.app_id === app.id)
  if (!view?.enabled || !view.items.length) return null
  return (
    <Section title="Needs attention" note={`${view.items.length} ${view.items.length === 1 ? 'download' : 'downloads'}`}
      aside={<Link {...appLinks.arrAppStuckDownloads(slug)} className="text-sm font-medium text-primary hover:underline">See all</Link>}>
      <RowList>{groupAttention(view.items).slice(0, 3).map((group) => <AttentionRow key={`${group.items[0].failed_import} ${group.name}`} app={app} group={group} settings={view} mixed />)}</RowList>
    </Section>
  )
}

const LatestActivity = ({ app }: { app: ArrApp }) => {
  const searched = useSearchHistory(app.id)
  const removed = useStuckRemovals(app.id)
  const now = Date.now()
  if (searched.error || removed.error) return <Section title="Latest activity"><Nothing>Couldn’t load the latest activity.</Nothing></Section>
  if (searched.loading || removed.loading) return <Skeleton className="h-48 rounded-xl" />
  const entries = latestActivity(searched.items, removed.items, 5)
  return (
    <Section title="Latest activity">
      {entries.length === 0 ? <Nothing>Nothing searched or removed in the last 30 days.</Nothing> : (
        <RowList>
          {entries.map((entry, n) => {
            const time = sinceText(entry.at, now)
            if ('searched' in entry) {
              const { pass, title } = entry.searched
              return <ActivityRow key={n} icon={PASS_ICONS[pass]} tint={PASS_TINTS[pass]} label={PASS_NAMES[pass]} {...splitEpisode(title)} note={SEARCHED_NOTES[pass]} time={time} />
            }
            const reason = removalReason(entry.removed)
            return <ActivityRow key={n} icon={faTrashCan} tint="text-status-warning" label="Stuck downloads" {...stuckShownTitle(entry.removed)} note={entry.removed.outcome === 'removed' ? `Removed. ${reason}` : reason} time={time} />
          })}
        </RowList>
      )}
    </Section>
  )
}

export default ArrAppPage
