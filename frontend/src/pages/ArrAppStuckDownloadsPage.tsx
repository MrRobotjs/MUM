import { useState } from 'react'
import { faRotate, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ArrAppFrame } from '../components/arrApps/ArrAppFrame'
import { ArrAppHelp } from '../components/arrApps/ArrAppHelp'
import { ActivityRow, ChangeSettings, Facts, Figures, GroupHeading, Nothing, RowList, RunButton, Section, SettingsButton, ShowMore, useDayTimes } from '../components/arrApps/ArrAppParts'
import { ArrMark } from '../components/arrApps/ArrMark'
import { JobStatusLine } from '../components/arrApps/JobStatusLine'
import { AttentionRow, RemovalRow } from '../components/arrApps/StuckDownloadRows'
import { useStuckChecks, useStuckRemovals } from '../hooks/useArrAppHistory'
import { useArrAppSummaries } from '../hooks/useArrAppSummaries'
import { useNow } from '../hooks/useNow'
import { useStuckDownloads } from '../hooks/useStuckDownloads'
import { groupAttention, groupByDay } from '../lib/arrAppHistory'
import type { ArrApp } from '../lib/arrApps'
import { sinceText } from '../lib/arrAppsOverview'
import { nextRunText } from '../lib/keepSearching'
import { STUCK_STATES, stuckFacts, stuckFigures, type StuckDownloads, type StuckItem, type StuckRun } from '../lib/stuckDownloads'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

const plural = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`

/** Stuck downloads for one Arr app: what the last check found, what was removed and the checks themselves. */
export const ArrAppStuckDownloadsPage = () => <ArrAppFrame>{(app, slug) => <StuckDownloadsContent app={app} slug={slug} />}</ArrAppFrame>

const StuckDownloadsContent = ({ app, slug }: { app: ArrApp; slug: string }) => {
  const { stuck, error, refresh } = useStuckDownloads()
  const { data: summaries } = useArrAppSummaries()
  const view = stuck.find((v) => v.app_id === app.id)
  const now = useNow(view?.state === 'scheduled' && view.next_run_at !== null)
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (!view) return <Skeleton className="h-64 w-full rounded-xl" />
  const last = view.runs.length ? view.runs[0] : undefined
  return (
    <>
      <PageHeader title="Stuck downloads" icon={<ArrMark kind={app.kind} className="size-9" />}
        description={<JobStatusLine appName={app.name} slug={slug} state={view.state} label={STUCK_STATES[view.state]} next={view.state === 'scheduled' ? nextRunText(view.next_run_at, now, 'check') : undefined} />}
        actions={<><RunButton app={app} job="check" disabled={view.state !== 'scheduled'} onStarted={refresh} /><ArrAppHelp app={app} /><SettingsButton app={app} slug={slug} tab="stuck-downloads" /></>} />

      <div className="grid gap-4 lg:grid-cols-2">
        <Section title="Last check" aside={<span className="text-sm text-muted-foreground">{last ? `${plural(last.checked, 'download')} checked, ${sinceText(last.finished_at, now)}` : 'Not checked yet'}</span>}>
          <div className="flex min-h-28 flex-col justify-center"><Figures figures={stuckFigures(summaries?.find((s) => s.app_id === app.id)?.stuck_downloads, view.dry_run)} /></div>
        </Section>
        <Section title="Settings" aside={<ChangeSettings slug={slug} tab="stuck-downloads" label={view.enabled ? 'Change' : 'Set up'} />}>
          {view.enabled ? <Facts facts={stuckFacts(view)} /> : <Nothing>Stuck downloads is off for {app.name}.</Nothing>}
        </Section>
      </div>

      <NeedsAttention app={app} view={view} />
      <Removed app={app} view={view} />
      <PastChecks app={app} />
    </>
  )
}

const NeedsAttention = ({ app, view }: { app: ArrApp; view: StuckDownloads }) => {
  const [filter, setFilter] = useState<'all' | 'stuck' | 'failed'>('all')
  const stuck = view.items.filter((i) => !i.failed_import), failed = view.items.filter((i) => i.failed_import)
  const total = view.items.length
  return (
    <Section title="Needs attention" note={total ? `${plural(total, 'download')}${view.enabled || !view.last_finished_at ? '' : ` at the last check, ${sinceText(view.last_finished_at, Date.now())}`}` : undefined}
      aside={stuck.length && failed.length ? (
        <Tabs value={filter} onValueChange={(next) => setFilter(next as typeof filter)}>
          <TabsList aria-label="Which downloads">
            <TabsTrigger value="all">All</TabsTrigger>
            <TabsTrigger value="stuck">Stuck {stuck.length}</TabsTrigger>
            <TabsTrigger value="failed">Failed imports {failed.length}</TabsTrigger>
          </TabsList>
        </Tabs>
      ) : null}>
      {total === 0 ? <Nothing>{view.enabled ? 'Nothing is stuck and no imports failed.' : 'Nothing is checked while Stuck downloads is off.'}</Nothing> : (
        <div className="space-y-6">
          {stuck.length && (filter !== 'failed' || !failed.length) ? <AttentionList app={app} view={view} title="Stuck" items={stuck} /> : null}
          {failed.length && (filter !== 'stuck' || !stuck.length) ? <AttentionList app={app} view={view} title="Failed imports" items={failed} /> : null}
        </div>
      )}
    </Section>
  )
}

/** Rows shown before Show more. */
const ROWS_SHOWN = 10

const AttentionList = ({ app, view, title, items }: { app: ArrApp; view: StuckDownloads; title: string; items: StuckItem[] }) => {
  const [all, setAll] = useState(false)
  const groups = groupAttention(items)
  return (
    <div>
      <GroupHeading>{title} · {items.length}</GroupHeading>
      <RowList>{(all ? groups : groups.slice(0, ROWS_SHOWN)).map((group) => <AttentionRow key={group.name} app={app} group={group} settings={view} />)}</RowList>
      {!all && groups.length > ROWS_SHOWN ? <ShowMore onClick={() => setAll(true)}>Show {groups.length - ROWS_SHOWN} more</ShowMore> : null}
    </div>
  )
}

const Removed = ({ app, view }: { app: ArrApp; view: StuckDownloads }) => {
  const { items, total, hasMore, loading, loadingMore, error, showMore } = useStuckRemovals(app.id)
  const { dayOf, timeOf } = useDayTimes()
  const now = Date.now()
  return (
    <Section title={view.dry_run ? 'Flagged for removal' : 'Removed'} note={loading || error ? undefined : `${total.toLocaleString('en-US')} in the last 30 days`}>
      {view.enabled && view.dry_run ? <p className="text-sm text-muted-foreground">This is a dry run: these would have been removed, but nothing is.</p> : null}
      {error ? <Nothing>Couldn’t load what was removed.</Nothing> : loading ? <Skeleton className="h-40" /> : items.length === 0 ? <Nothing>{view.dry_run ? 'Nothing flagged in the last 30 days.' : 'Nothing removed in the last 30 days.'}</Nothing> : (
        <div className="space-y-5">
          {groupByDay(items, (r) => dayOf(r.occurred_at, now)).map((group) => (
            <div key={group.day}>
              <GroupHeading>{group.day}</GroupHeading>
              <RowList>{group.items.map((r, n) => <RemovalRow key={`${r.occurred_at} ${n}`} app={app} removal={r} time={timeOf(r.occurred_at, now)} />)}</RowList>
            </div>
          ))}
          {hasMore ? <ShowMore onClick={showMore} busy={loadingMore} /> : null}
        </div>
      )}
    </Section>
  )
}

const PastChecks = ({ app }: { app: ArrApp }) => {
  const { checks, loading, error } = useStuckChecks(app.id)
  const [all, setAll] = useState(false)
  const now = Date.now()
  return (
    <Section title="Past checks">
      {error ? <Nothing>Couldn’t load the past checks.</Nothing> : loading ? <Skeleton className="h-24" /> : checks.length === 0 ? <Nothing>No checks yet.</Nothing> : (
        <div>
          <RowList>{(all ? checks : checks.slice(0, 5)).map((check) => <CheckRow key={check.started_at} check={check} time={sinceText(check.finished_at, now)} />)}</RowList>
          {!all && checks.length > 5 ? <ShowMore onClick={() => setAll(true)} /> : null}
        </div>
      )}
    </Section>
  )
}

const CheckRow = ({ check, time }: { check: StuckRun; time: string }) => {
  if (check.code === 'failed' || check.code === 'stopped')
    return <ActivityRow icon={faTriangleExclamation} tint="text-destructive" name={check.code === 'failed' ? 'The check failed' : 'The check was stopped'} note={check.message} time={time} />
  const found = [check.struck ? `${check.struck} without progress` : '', check.failed_imports ? plural(check.failed_imports, 'failed import') : '', check.removed ? `${check.removed} removed` : ''].filter(Boolean).join(', ')
  return <ActivityRow icon={faRotate} name={`${check.checked} checked`} note={found || 'Nothing stuck'} time={time} />
}

export default ArrAppStuckDownloadsPage
