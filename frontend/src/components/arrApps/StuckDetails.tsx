import type { ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpRightFromSquare, faCircleInfo } from '@fortawesome/free-solid-svg-icons'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ARR_APPS, arrOpenURL, type ArrApp } from '../../lib/arrApps'
import { STUCK_OUTCOME_NOTES, STUCK_OUTCOMES, STUCK_REASONS, stuckProgress, stuckShownTitle, type StuckItem, type StuckRemoval, type StuckSettings } from '../../lib/stuckDownloads'
import { Poster } from '../library/LibraryOverview'
import { PosterStatusBadge } from '../discover/StatusBadges'
import { Button } from '@/components/ui/button'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { cn } from '@/lib/utils'

/** What the dialog shows: a download that needs attention now, or one removed lately. */
export type StuckDetailsSubject = { kind: 'item'; item: StuckItem; settings: StuckSettings } | { kind: 'removal'; removal: StuckRemoval }

/** The status badge on a poster and at the top of its details. */
export function stuckBadge(subject: StuckDetailsSubject): { tone: 'warning' | 'danger' | 'info'; label: string } {
  if (subject.kind === 'item') return subject.item.failed_import ? { tone: 'danger', label: 'Import failed' } : { tone: 'warning', label: 'Stuck' }
  const { outcome } = subject.removal
  return { tone: outcome === 'removed' ? 'info' : outcome === 'failed' || outcome === 'unconfirmed' ? 'danger' : 'warning', label: STUCK_OUTCOMES[outcome] }
}

/**
 * Everything MUM knows about one download: why it's here, how close it is to
 * removal or what happened when it was removed, when, and its release name.
 */
export const StuckDetails = ({ app, subject, open, onOpenChange }: { app: ArrApp; subject: StuckDetailsSubject; open: boolean; onOpenChange: (open: boolean) => void }) => {
  const { formatTimestamp } = useAccountDisplay()
  const media = subject.kind === 'item' ? subject.item : subject.removal
  const { name, detail } = stuckShownTitle(media)
  const badge = stuckBadge(subject)
  const appName = ARR_APPS[app.kind].name
  const page = subject.kind === 'item' ? 'activity/queue' : 'activity/history'
  return (
    <ResponsiveDialog size="md" icon={faCircleInfo} open={open} onOpenChange={onOpenChange} title={detail ? `${name} (${detail})` : name}
      footer={
        <>
          <Button variant="outline" asChild>
            <a href={`${arrOpenURL(app).replace(/\/+$/, '')}/${page}`} target="_blank" rel="noopener noreferrer">
              <FontAwesomeIcon icon={faArrowUpRightFromSquare} />{subject.kind === 'item' ? `Open ${appName}’s queue` : `Open ${appName}’s history`}
            </a>
          </Button>
          <Button onClick={() => onOpenChange(false)}>Close</Button>
        </>
      }>
      <div className="flex flex-col gap-5 sm:flex-row">
        <div className="relative w-32 shrink-0 self-center sm:self-start">
          <Poster url={media.poster_url} title={name} className={cn(ARR_APPS[app.kind].art, 'w-full rounded-lg shadow-md')} />
        </div>
        <div className="min-w-0 flex-1 space-y-4 text-sm">
          <PosterStatusBadge tone={badge.tone}>{badge.label}</PosterStatusBadge>
          {subject.kind === 'item' ? (
            <>
              <Part title="Why it’s here">
                {subject.item.failed_import ? `It finished downloading, but ${appName} couldn’t import it.` : 'It hasn’t made progress at the last checks.'}
                {subject.item.note ? <Quote>{subject.item.note}</Quote> : null}
              </Part>
              <Part title="What happens next">
                {stuckProgress(subject.item, subject.settings, appName)}
                {!subject.settings.enabled || (subject.item.failed_import && !subject.settings.remove_failed_imports) ? null : <StrikePips strikes={subject.item.strikes} of={subject.settings.strikes} className="mt-2 max-w-48" />}
              </Part>
              <Part title="When">
                First seen {formatTimestamp(subject.item.first_seen_at)}. Last checked {formatTimestamp(subject.item.checked_at)}.
              </Part>
            </>
          ) : (
            <>
              <Part title="Why it was removed">
                {STUCK_REASONS[subject.removal.reason]}{subject.removal.reason === 'returned' ? ': it was removed in the last 7 days and came back, so it was removed again at once.' : '.'}
                {subject.removal.note ? <Quote>{subject.removal.note}</Quote> : null}
              </Part>
              <Part title="What happened">{STUCK_OUTCOME_NOTES[subject.removal.outcome]}</Part>
              <Part title="When">{formatTimestamp(subject.removal.occurred_at)}</Part>
            </>
          )}
          <Part title="Release name">
            <span className="block font-mono text-xs break-all">{media.title}</span>
            <span className="mt-1 block text-xs text-muted-foreground">
              The download’s own name, as it appears in the queue. The title above is what {appName} matched it to or, when it didn’t, what MUM read from this name.
            </span>
          </Part>
        </div>
      </div>
    </ResponsiveDialog>
  )
}

/** The checks in a row without progress, out of how many remove a download. */
export const StrikePips = ({ strikes, of, className }: { strikes: number; of: number; className?: string }) => (
  <div className={className} role="img" aria-label={`${strikes} of ${of} checks`} title={`${strikes} of ${of} checks`}>
    <div className="flex gap-0.5">
      {Array.from({ length: of }, (_, i) => <div key={i} className={i < strikes ? 'h-1 flex-1 rounded-full bg-status-warning' : 'h-1 flex-1 rounded-full bg-muted'} />)}
    </div>
  </div>
)

const Part = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className="space-y-1">
    <h3 className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">{title}</h3>
    <div className="leading-relaxed">{children}</div>
  </section>
)

const Quote = ({ children }: { children: ReactNode }) => (
  <span className="mt-1.5 block rounded-md border-l-2 border-status-warning bg-muted/40 px-3 py-2 text-xs">{children}</span>
)
