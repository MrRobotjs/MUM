import { useState } from 'react'
import { faClock, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components'
import { ArrAppFrame } from '../components/arrApps/ArrAppFrame'
import { ArrAppHelp } from '../components/arrApps/ArrAppHelp'
import { ActivityRow, Budgets, ChangeSettings, Facts, GroupHeading, Nothing, RowList, RunButton, Section, SettingsButton, ShowMore, useDayTimes } from '../components/arrApps/ArrAppParts'
import { LibraryBar } from '../components/arrApps/ArrAppsLibraryHealth'
import { ArrMark, ARR_LOOK } from '../components/arrApps/ArrMark'
import { JobStatusLine } from '../components/arrApps/JobStatusLine'
import { useCooldownTitles, useSearchHistory, useSearchRuns } from '../hooks/useArrAppHistory'
import { useArrAppsOverview } from '../hooks/useArrAppsOverview'
import { useKeepSearching } from '../hooks/useKeepSearching'
import { useNow } from '../hooks/useNow'
import { groupByDay, searchEntries, splitEpisode } from '../lib/arrAppHistory'
import type { ArrApp } from '../lib/arrApps'
import { cooldownSpan, overviewCount, sinceText } from '../lib/arrAppsOverview'
import { KEEP_SEARCHING_STATES, PASS_ICONS, PASS_NAMES, PASS_TINTS, RUN_OUTCOMES, keepSearchingBudgets, keepSearchingFacts, nextRunText, splitRunTitle, type KeepSearchingPass, type KeepSearchingRun } from '../lib/keepSearching'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

/** Keep searching for one Arr app: what's left to search, its budget and settings, what waits and what was searched for. */
export const ArrAppKeepSearchingPage = () => <ArrAppFrame>{(app, slug) => <KeepSearchingContent app={app} slug={slug} />}</ArrAppFrame>

const KeepSearchingContent = ({ app, slug }: { app: ArrApp; slug: string }) => {
  const { searches, error, refresh } = useKeepSearching()
  const { overview } = useArrAppsOverview()
  const search = searches.find((s) => s.app_id === app.id)
  const library = overview?.apps.find((a) => a.app_id === app.id)?.library
  const now = useNow(search?.state === 'scheduled' && search.next_run_at !== null)
  if (error) return <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>
  if (!search) return <Skeleton className="h-64 w-full rounded-xl" />
  const budgets = keepSearchingBudgets(search)
  return (
    <>
      <PageHeader title="Keep searching" icon={<ArrMark kind={app.kind} className="size-9" />}
        description={<JobStatusLine appName={app.name} slug={slug} state={search.state} label={KEEP_SEARCHING_STATES[search.state]} next={search.state === 'scheduled' ? nextRunText(search.next_run_at, now) : undefined} />}
        actions={<><RunButton app={app} job="search" disabled={search.state !== 'scheduled'} onStarted={refresh} /><ArrAppHelp app={app} /><SettingsButton app={app} slug={slug} tab="keep-searching" /></>} />

      <Section title="Library health" note={library ? `${overviewCount(library.tracked)} wanted` : undefined}>
        {library ? <LibraryBar library={library} /> : overview ? <Nothing>Shown after the first run.</Nothing> : <Skeleton className="h-24" />}
      </Section>

      <div className="grid gap-4 lg:grid-cols-2">
        <Section title="Hourly budget" aside={<span className="text-sm text-muted-foreground">{overviewCount(search.searches_24h)} {search.searches_24h === 1 ? 'search' : 'searches'} in the last day</span>}>
          {!search.enabled ? <Nothing>Nothing is searched.</Nothing> : budgets.length ? <Budgets budgets={budgets} /> : <Nothing>No hourly limit.</Nothing>}
        </Section>
        <Section title="Settings" aside={<ChangeSettings slug={slug} tab="keep-searching" label={search.enabled ? 'Change' : 'Set up'} />}>
          {search.enabled ? <Facts facts={keepSearchingFacts(search)} /> : <Nothing>Keep searching is off for {app.name}.</Nothing>}
        </Section>
      </div>

      <Cooldown app={app} />
      <SearchHistory app={app} />
    </>
  )
}

const Cooldown = ({ app }: { app: ArrApp }) => {
  const [pass, setPass] = useState<KeepSearchingPass | 'all'>('all')
  const { items, total, hasMore, loading, loadingMore, error, showMore } = useCooldownTitles(app.id, pass)
  const now = useNow(items.length > 0)
  return (
    <Section title="Cooldown" note={loading || error ? undefined : `${overviewCount(total)} ${total === 1 ? 'title' : 'titles'}`}
      aside={
        <Tabs value={pass} onValueChange={(next) => setPass(next as typeof pass)}>
          <TabsList aria-label="Which searches">
            <TabsTrigger value="all">All</TabsTrigger>
            {(['missing', 'cutoff', 'upgrade'] as const).map((p) => <TabsTrigger key={p} value={p}>{PASS_NAMES[p]}</TabsTrigger>)}
          </TabsList>
        </Tabs>
      }>
      <p className="text-sm text-muted-foreground">Searched lately, so they wait before being searched again. Soonest first.</p>
      {error ? <Nothing>Couldn’t load what’s in cooldown.</Nothing> : loading ? <Skeleton className="h-40" /> : items.length === 0 ? <Nothing>Nothing is in cooldown.</Nothing> : (
        <div>
          <RowList>
            {items.map((c, n) => (
              <ActivityRow key={n} icon={PASS_ICONS[c.pass]} tint={PASS_TINTS[c.pass]} label={PASS_NAMES[c.pass]} {...splitEpisode(c.title || 'Untitled')}
                note={`Searched ${sinceText(c.searched_at, now)}`} time={Date.parse(c.ready_at) <= now ? 'Ready' : `in ${cooldownSpan(Date.parse(c.ready_at) - now)}`} timeTint={`font-medium ${ARR_LOOK[app.kind].text}`} />
            ))}
          </RowList>
          {hasMore ? <ShowMore onClick={showMore} busy={loadingMore} /> : null}
        </div>
      )}
    </Section>
  )
}

/** Runs shown before Show more. */
const RUNS_SHOWN = 15

const SearchHistory = ({ app }: { app: ArrApp }) => {
  const [view, setView] = useState<'searches' | 'runs'>('searches')
  const [runsShown, setRunsShown] = useState(RUNS_SHOWN)
  const history = useSearchHistory(app.id)
  const { runs, loading: runsLoading, error: runsError } = useSearchRuns(app.id)
  const { dayOf, timeOf } = useDayTimes()
  const now = Date.now()
  const entries = searchEntries(history.items, runs, history.hasMore)
  const loading = view === 'searches' ? history.loading : runsLoading
  const failed = view === 'searches' ? history.error : runsError
  const empty = view === 'searches' ? entries.length === 0 : runs.length === 0
  return (
    <Section title="Search history" note={view === 'searches' ? 'last 30 days' : 'latest 50 runs'}
      aside={
        <Tabs value={view} onValueChange={(next) => setView(next as typeof view)}>
          <TabsList aria-label="What to show">
            <TabsTrigger value="searches">Searches</TabsTrigger>
            <TabsTrigger value="runs">All runs</TabsTrigger>
          </TabsList>
        </Tabs>
      }>
      {failed ? <Nothing>Couldn’t load the search history.</Nothing> : loading ? <Skeleton className="h-40" /> : empty ? <Nothing>{view === 'searches' ? 'Nothing searched in the last 30 days.' : 'No runs yet.'}</Nothing> : view === 'searches' ? (
        <div className="space-y-5">
          {groupByDay(entries, (entry) => dayOf(entry.at, now)).map((group) => (
            <div key={group.day}>
              <GroupHeading>{group.day}</GroupHeading>
              <RowList>
                {group.items.map((entry, n) => 'searched' in entry ? (
                  <ActivityRow key={n} icon={PASS_ICONS[entry.searched.pass]} tint={PASS_TINTS[entry.searched.pass]} label={PASS_NAMES[entry.searched.pass]} {...splitEpisode(entry.searched.title)}
                    note={entry.searched.pass === 'cutoff' ? 'Below cutoff' : PASS_NAMES[entry.searched.pass]} time={timeOf(entry.at, now)} />
                ) : <FailedRun key={n} run={entry.failed} time={timeOf(entry.at, now)} />)}
              </RowList>
            </div>
          ))}
          {history.hasMore ? <ShowMore onClick={history.showMore} busy={history.loadingMore} /> : null}
        </div>
      ) : (
        <div className="space-y-5">
          {groupByDay(runs.slice(0, runsShown), (run) => dayOf(run.finished_at, now)).map((group) => (
            <div key={group.day}>
              <GroupHeading>{group.day}</GroupHeading>
              <RowList>{group.items.map((run, n) => <RunRow key={n} run={run} time={timeOf(run.finished_at, now)} />)}</RowList>
            </div>
          ))}
          {runs.length > runsShown ? <ShowMore onClick={() => setRunsShown(runs.length)} /> : null}
        </div>
      )}
    </Section>
  )
}

const FailedRun = ({ run, time }: { run: KeepSearchingRun; time: string }) => (
  <ActivityRow icon={faTriangleExclamation} tint="text-destructive" name="The run failed" note={run.message || 'Tries again at the next run'} time={time} />
)

/** One run: what it searched for, or why it searched nothing. */
const RunRow = ({ run, time }: { run: KeepSearchingRun; time: string }) => {
  if (run.code === 'failed') return <FailedRun run={run} time={time} />
  if (!run.titles.length) return <ActivityRow icon={faClock} name={RUN_OUTCOMES[run.code]} note={run.message} time={time} />
  const titles = run.titles.map(splitRunTitle)
  const count = run.missing_searched + run.upgrades_searched
  return <ActivityRow icon={PASS_ICONS[titles[0].pass]} tint={PASS_TINTS[titles[0].pass]} label={PASS_NAMES[titles[0].pass]} name={`Searched ${count} ${count === 1 ? 'title' : 'titles'}`} note={titles.map((t) => t.title).join(', ')} time={time} />
}

export default ArrAppKeepSearchingPage
