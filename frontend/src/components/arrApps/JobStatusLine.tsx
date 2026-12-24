import { Link } from '@tanstack/react-router'
import { appLinks } from '../../router/appLinks'
import type { StuckState } from '../../lib/stuckDownloads'
import { cn } from '@/lib/utils'

/** Under the title of an app's Keep searching or Stuck downloads page: "Sonarr++ · ● On · Next run in 4m 31s". */
export const JobStatusLine = ({ appName, slug, state, label, next }: { appName: string; slug: string; state: StuckState; label: string; next?: string }) => (
  <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
    <Link {...appLinks.arrApp(slug)} className="hover:underline">{appName}</Link>
    <span aria-hidden="true">·</span>
    <span className={cn('inline-flex items-center gap-1.5', state === 'scheduled' ? 'text-status-success' : state === 'paused' ? 'text-status-warning' : state === 'running' && 'text-primary')}>
      <span aria-hidden="true" className="size-2 rounded-full bg-current" />{label}
    </span>
    {next ? <><span aria-hidden="true">·</span><span className="whitespace-nowrap tabular-nums">{next}</span></> : null}
  </p>
)

export default JobStatusLine
