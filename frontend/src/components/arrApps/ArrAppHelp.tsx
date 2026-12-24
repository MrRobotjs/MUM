import { useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleQuestion } from '@fortawesome/free-solid-svg-icons'
import { useStuckDownloads } from '../../hooks/useStuckDownloads'
import { useKeepSearching } from '../../hooks/useKeepSearching'
import { ARR_APPS, type ArrApp } from '../../lib/arrApps'
import { STUCK_OUTCOME_NOTES, STUCK_OUTCOMES, describeStuckDownloads } from '../../lib/stuckDownloads'
import { PASS_ICONS, PASS_NAMES, PASS_TINTS, RUN_OUTCOMES, describeKeepSearching, type KeepSearchingRun, type SearchedFrom } from '../../lib/keepSearching'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { cn } from '@/lib/utils'

/** What each Keep searching run outcome means. */
const RUN_NOTES: Record<KeepSearchingRun['code'], string> = {
  searched: 'It asked the app to search for the titles listed.',
  nothing_to_search: 'Everything wanted is downloaded or was searched for recently.',
  cap_reached: 'Every search it may make has used up its hourly limit, so it waits until searches from an hour ago drop off.',
  queue_full: 'The download queue already holds as many downloads as allowed, so it waits for it to empty.',
  outside_window: 'The time is outside the allowed search window, so it waits for the window to open.',
  failed: 'The app couldn’t be reached or answered with an error.',
  stopped: 'MUM was shutting down during the run.',
}

/** Which search a searched title came from, as the icon beside it shows. */
const PASS_NOTES: Record<SearchedFrom, string> = {
  missing: 'Searched because it has no file yet.',
  cutoff: 'Searched because its file is below the cutoff of its quality profile.',
  upgrade: 'Searched for a better release although its file already meets the cutoff.',
  request: 'Searched because someone requested it in MUM.',
}

/**
 * Help for one Arr app's pages: what MUM does with the app, what each part of
 * them means, and how this app is set up right now.
 */
export const ArrAppHelp = ({ app }: { app: ArrApp }) => {
  const [open, setOpen] = useState(false)
  const { stuck } = useStuckDownloads()
  const { searches } = useKeepSearching()
  const appName = ARR_APPS[app.kind].name
  const view = stuck.find((v) => v.app_id === app.id)
  const search = searches.find((s) => s.app_id === app.id)
  const wanted = ARR_APPS[app.kind].searches
  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}><FontAwesomeIcon icon={faCircleQuestion} />Help</Button>
      <ResponsiveDialog size="md" icon={faCircleQuestion} open={open} onOpenChange={setOpen} title={`How ${app.name} works in MUM`}
        footer={<Button onClick={() => setOpen(false)}>Close</Button>}>
        <div className="space-y-6 text-sm leading-relaxed">
          <p>
            MUM watches {app.name} and does two jobs for it on a timer: <strong>Stuck downloads</strong> clears out downloads that stopped moving,
            and <strong>Keep searching</strong> looks again for {wanted} that are missing or could be better. Each job can be turned on and set up separately
            with the gear button at the top.
          </p>

          <Topic title="The app’s pages">
            <p>
              In the sidebar, the app opens into three pages: <strong>Overview</strong> shows how both jobs are doing, what needs attention and what happened
              lately; <strong>Keep searching</strong> and <strong>Stuck downloads</strong> show everything about each job.
            </p>
            <p>Under the app’s name: the app type, whether MUM can reach it (<strong>Connected</strong> or <strong>Unreachable</strong>, checked every minute; hover to see when) and its version.</p>
            <p>Each job shows its state: <strong>On</strong>, <strong>Off</strong>, running right now, or <strong>Paused</strong> while the app can’t be reached.</p>
          </Topic>

          <Topic title="Stuck downloads">
            <p>
              Every check reads {appName}’s download queue. A download that made no progress since the last check, or that the download client says is stalled,
              gets a <strong>strike</strong>. When it collects enough strikes in a row, MUM removes it from the queue and the download client and, if set to,
              asks {appName} to search for another copy. A download that moves again starts over at zero.
            </p>
            <p>
              Some downloads are never struck: new ones still inside the allowed download time, ones bigger than the size limit, ones queued or paused in the
              download client, and finished ones waiting to be imported.
            </p>
            <p>
              <strong>Import failed</strong> means the file downloaded but {appName} couldn’t import it, for example because it didn’t match what it
              expected. These get strikes only when <strong>Remove failed imports</strong> is on; otherwise they’re <strong>Listed only</strong> and stay until
              they’re sorted out in {appName}.
            </p>
            <p>
              <strong>Dry run</strong> does everything except remove: downloads that would have been removed are listed as <strong>Would remove</strong>, so the
              settings can be tried safely first.
            </p>
            <p>A download that was removed and comes back within 7 days is removed again at once, shown as <strong>Grabbed again</strong>.</p>
            {view?.enabled ? <Now>{describeStuckDownloads(view)}.</Now> : <Now>Stuck downloads is off for {app.name}.</Now>}
          </Topic>

          <Topic title="Needs attention">
            <p>
              What the last check found: <strong>Stuck</strong> downloads and <strong>Failed imports</strong>, with those of one title on one row. The bars at the end of
              a row are its strikes; when they’re all filled it’s removed. Rows without bars aren’t counted toward removal.
            </p>
            <p>Click a row to see why it’s there, what happens next, when it was first seen and its release name.</p>
          </Topic>

          <Topic title="Removed">
            <p>The downloads removed in the last 30 days, or that would have been in a dry run, newest day first. Click one to see what happened:</p>
            <dl className="space-y-1.5">
              {(Object.keys(STUCK_OUTCOMES) as (keyof typeof STUCK_OUTCOMES)[]).map((outcome) => (
                <Term key={outcome} name={STUCK_OUTCOMES[outcome]}>{STUCK_OUTCOME_NOTES[outcome]}</Term>
              ))}
            </dl>
          </Topic>

          <Topic title="Keep searching">
            <p>
              {appName} only searches on its own when something is added or a new release shows up in its feeds. Keep searching makes it look again, a few titles
              at a time, in up to three searches: <strong>missing</strong> {wanted}, ones <strong>below the cutoff</strong> of their quality profile, and
              <strong>upgrades</strong> of ones that already meet it. Each has its own batch, cooldown and hourly limit, and <strong>Hourly budget</strong> shows how much
              of each hour’s limit is used. Titles already downloading are skipped, and runs can be kept to an allowed time window.
            </p>
            <p>The <Link {...appLinks.arrAppsOverview()} className="font-medium underline underline-offset-4">Overview</Link> shows Keep searching for every app together.</p>
            {search?.enabled ? <Now>{describeKeepSearching(app.kind, search)}.</Now> : <Now>Keep searching is off for {app.name}.</Now>}
          </Topic>

          <Topic title="Library health and Cooldown">
            <p>
              <strong>Library health</strong> splits everything {app.name} wants: <strong>eligible</strong> titles can be searched now, ones in a cooldown were
              searched lately and wait, and <strong>unreleased</strong> ones aren’t out yet. <strong>Cooldown</strong> lists the waiting titles and when each is ready again.
            </p>
          </Topic>

          <Topic title="Search history">
            <p>What was searched for in the last 30 days, newest first. <strong>All runs</strong> shows the latest 50 runs, with the ones that searched nothing. The icon beside a title shows which search picked it:</p>
            <dl className="space-y-1.5">
              {(Object.keys(PASS_NOTES) as SearchedFrom[]).map((pass) => (
                <Term key={pass} name={<span className="inline-flex items-center gap-1.5"><FontAwesomeIcon icon={PASS_ICONS[pass]} className={cn('text-xs', PASS_TINTS[pass])} />{PASS_NAMES[pass]}</span>}>{PASS_NOTES[pass]}</Term>
              ))}
            </dl>
            <p>A run ends in one of these:</p>
            <dl className="space-y-1.5">
              {(Object.keys(RUN_OUTCOMES) as KeepSearchingRun['code'][]).map((code) => (
                <Term key={code} name={RUN_OUTCOMES[code]}>{RUN_NOTES[code]}</Term>
              ))}
            </dl>
          </Topic>

          <Topic title="Titles and posters">
            <p>
              The title is what {appName} matched the download to. When it couldn’t match it, MUM reads the title from the release name
              instead{app.kind === 'lidarr' ? '' : ' and finds a poster for it'}, so it can still show something recognisable. The details show the release name as it is.
            </p>
          </Topic>
        </div>
      </ResponsiveDialog>
    </>
  )
}

const Topic = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className="space-y-2">
    <h3 className="text-base font-semibold">{title}</h3>
    {children}
  </section>
)

const Term = ({ name, children }: { name: ReactNode; children: ReactNode }) => (
  <div className="grid gap-x-3 sm:grid-cols-[9rem_1fr]">
    <dt className="font-medium">{name}</dt>
    <dd className="text-muted-foreground">{children}</dd>
  </div>
)

/** How this app is set up right now. */
const Now = ({ children }: { children: ReactNode }) => (
  <p className="rounded-md bg-muted/40 px-3 py-2 text-muted-foreground"><span className="font-medium text-foreground">Right now: </span>{children}</p>
)
