import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faPlay } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { useAuth } from '../../contexts/AuthContext'
import { useNow } from '../../hooks/useNow'
import { ARR_APPS } from '../../lib/arrApps'
import { ELIGIBLE_TEXT, cooldownSpan, overviewBudget, overviewChips, overviewCount, overviewFooter, type OverviewApp } from '../../lib/arrAppsOverview'
import { PASS_ICONS, PASS_NAMES, PASS_TINTS, searchNow } from '../../lib/keepSearching'
import { appLinks } from '../../router/appLinks'
import { ARR_LOOK, ArrMark } from './ArrMark'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

/**
 * One app on the overview: whether Keep searching is on, what is wanted and
 * could be searched, its cooldown schedule, the hour's budget, its
 * settings and when it last and next searches.
 */
export const ArrAppOverviewCard = ({ app, slug, now, onRan }: { app: OverviewApp; slug: string; now: number; onRan: () => unknown }) => {
  const { success, error: showError } = useAlerts()
  const { hasPermission } = useAuth()
  const [running, setRunning] = useState(false)
  const runNow = async () => {
    setRunning(true)
    try {
      await searchNow(app)
      success(`Searching ${app.name} now.`)
      await onRan()
    } catch (err) {
      showError(`Couldn’t start a run: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setRunning(false)
    }
  }
  const on = app.enabled && app.app_enabled
  const footer = overviewFooter(app, useNow(on && !app.running && app.next_run_at !== null))
  const off = !app.enabled ? 'Keep searching is off. Nothing is searched.' : 'The app is off. Searching is paused.'
  return (
    <Card>
      <CardContent className="space-y-4">
        <div className="flex items-center gap-3">
          <ArrMark kind={app.type} className="size-8" />
          <div className="min-w-0 flex-1">
            <Link {...appLinks.arrApp(slug)} className={cn('block w-fit max-w-full truncate text-lg leading-tight font-semibold hover:underline', !on && 'text-muted-foreground')}>{app.name}</Link>
            <p className={cn('text-xs font-medium tracking-wide uppercase', on ? ARR_LOOK[app.type].text : 'text-muted-foreground')}>{ARR_APPS[app.type].name}{app.is_4k ? ' · 4K' : ''}</p>
          </div>
          <Badge variant={on ? 'success' : 'secondary'} className="self-start">{on ? 'On' : 'Off'}</Badge>
        </div>

        <dl className="grid grid-cols-3 divide-x text-center">
          {([['Wanted', overviewCount(app.wanted), ''], ['Eligible', overviewCount(app.eligible), on ? ELIGIBLE_TEXT : ''], ['Searched (24h)', overviewCount(app.searched), on ? 'text-primary' : '']] as const).map(([label, value, tint]) => (
            <div key={label} className="flex flex-col-reverse gap-1 px-2">
              <dd className={cn('text-2xl font-semibold tabular-nums', tint || (!on && 'text-muted-foreground'))}>{value}</dd>
              <dt className="text-xs tracking-wide text-muted-foreground uppercase">{label}</dt>
            </div>
          ))}
        </dl>

        <div className="space-y-2 rounded-lg border p-3">
          <div className="flex justify-between gap-2 text-xs tracking-wide text-muted-foreground uppercase">
            <span>Cooldown schedule</span>
            {on ? <span>{app.cooldown_next.length} of {app.cooldown_total} in cooldown</span> : null}
          </div>
          {on && app.cooldown_next.length ? (
            <ul className="min-h-20 space-y-1.5">
              {app.cooldown_next.map((c, i) => (
                <li key={i} className="flex items-center gap-2 text-sm">
                  <FontAwesomeIcon icon={PASS_ICONS[c.pass]} className={cn('text-xs', PASS_TINTS[c.pass])} title={PASS_NAMES[c.pass]} />
                  <span className="min-w-0 flex-1 truncate">{c.title || 'Untitled'}</span>
                  <span className={cn('shrink-0 text-xs font-medium tabular-nums', ARR_LOOK[app.type].text)}>{cooldownSpan(Date.parse(c.ready_at) - now)}</span>
                </li>
              ))}
            </ul>
          ) : <p className="flex min-h-20 items-center justify-center text-center text-sm text-muted-foreground italic">{on ? 'Nothing is in cooldown.' : off}</p>}
        </div>

        <div className="space-y-2 rounded-lg border p-3">
          <div className="flex justify-between gap-2 text-xs tracking-wide text-muted-foreground"><span className="uppercase">Hourly budget</span><span className="tabular-nums">{overviewBudget(app)}</span></div>
          <Progress value={app.hourly_cap ? Math.min(100, (app.hourly_used / app.hourly_cap) * 100) : 0} aria-label={`Hourly budget: ${overviewBudget(app)}`} />
        </div>

        <ul className="flex flex-wrap gap-1.5">
          {overviewChips(app.chips).map((chip) => (
            <li key={chip.label}><Badge variant="outline" className="gap-1 font-normal"><span className="text-muted-foreground">{chip.label}</span><span className={cn('font-medium', on && chip.on && ELIGIBLE_TEXT)}>{chip.value}</span></Badge></li>
          ))}
        </ul>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-3">
          <div className="space-y-0.5 text-muted-foreground">
            <p className="text-sm tabular-nums">{footer.next}</p>
            <p className="text-xs">{footer.last}</p>
          </div>
          {hasPermission('keep_searching') && <Button variant="outline" size="sm" className={cn(on && ARR_LOOK[app.type].text)} onClick={() => void runNow()} disabled={!on || app.running || running}>
            {running ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPlay} />}Run now
          </Button>}
        </div>
      </CardContent>
    </Card>
  )
}

export default ArrAppOverviewCard
