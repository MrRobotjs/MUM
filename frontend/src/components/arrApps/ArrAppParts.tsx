import { useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { faGear, faPlay, faRotate } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { useAuth } from '../../contexts/AuthContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import type { ArrApp } from '../../lib/arrApps'
import { arrAppSettingsTabs } from '../../lib/arrAppSettings'
import { sinceText } from '../../lib/arrAppsOverview'
import { searchNow, type KeepSearchingBudget } from '../../lib/keepSearching'
import { checkStuckNow } from '../../lib/stuckDownloads'
import { appLinks, type ArrAppSettingsTab } from '../../router/appLinks'
import { ARR_LOOK } from './ArrMark'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

/** A titled card on an Arr app's page, with a note beside the title and something at its end. */
export const Section = ({ title, note, aside, children }: { title: string; note?: ReactNode; aside?: ReactNode; children: ReactNode }) => (
  <Card>
    <CardContent className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
        <h2 className="text-lg font-semibold">{title}{note ? <span className="ml-1.5 text-sm font-normal text-muted-foreground">{note}</span> : null}</h2>
        {aside}
      </div>
      {children}
    </CardContent>
  </Card>
)

/** Three figures side by side, such as Wanted, Eligible and Searched. */
export const Figures = ({ figures }: { figures: { label: string; value: string; tint?: string }[] }) => (
  <dl className="grid grid-cols-3 divide-x text-center">
    {figures.map((f) => (
      <div key={f.label} className="flex flex-col-reverse gap-1 px-2">
        <dd className={cn('text-2xl font-semibold tabular-nums', f.tint)}>{f.value}</dd>
        <dt className="text-xs tracking-wide text-muted-foreground uppercase">{f.label}</dt>
      </div>
    ))}
  </dl>
)

/** Names and values, one a line, such as an app's settings. */
export const Facts = ({ facts }: { facts: { label: string; value: string }[] }) => (
  <dl className="space-y-2.5 text-sm">
    {facts.map((f) => (
      <div key={f.label} className="flex justify-between gap-4">
        <dt className="shrink-0 text-muted-foreground">{f.label}</dt>
        <dd className="min-w-0 text-right">{f.value}</dd>
      </div>
    ))}
  </dl>
)

/** How much of each search's hour is used. */
export const Budgets = ({ budgets, suffix = '' }: { budgets: KeepSearchingBudget[]; suffix?: string }) => (
  <div className="space-y-3">
    {budgets.map((b) => (
      <div key={b.pass} className="space-y-1.5 text-sm">
        <div className="flex justify-between gap-2"><span className="text-muted-foreground">{b.label}{suffix}</span><span className="tabular-nums">{b.used} / {b.cap}</span></div>
        <Progress value={Math.min(100, (b.used / b.cap) * 100)} aria-label={`${b.label} searches this hour: ${b.used} of ${b.cap}`} />
      </div>
    ))}
  </div>
)

/** The link from a page to the settings it shows, for whoever can change them. */
export const ChangeSettings = ({ slug, tab, label = 'Change' }: { slug: string; tab: ArrAppSettingsTab; label?: string }) => {
  const { hasPermission } = useAuth()
  if (!arrAppSettingsTabs(hasPermission).includes(tab)) return null
  return <Link {...appLinks.arrAppSettings(slug, tab)} className="text-sm font-medium text-primary hover:underline">{label}</Link>
}

/** The gear at the top of a page, for whoever can change the settings it opens. */
export const SettingsButton = ({ app, slug, tab }: { app: ArrApp; slug: string; tab?: ArrAppSettingsTab }) => {
  const { hasPermission } = useAuth()
  const tabs = arrAppSettingsTabs(hasPermission)
  if (tab ? !tabs.includes(tab) : tabs.length === 0 && !hasPermission('remove_arr_apps')) return null
  return (
    <Button variant="outline" size="icon" asChild>
      <Link {...appLinks.arrAppSettings(slug, tab)} aria-label={`${app.name} settings`}><FontAwesomeIcon icon={faGear} /></Link>
    </Button>
  )
}

/** Starts a search run or a check for stuck downloads now, for whoever may. */
export const RunButton = ({ app, job, disabled, onStarted, size }: { app: ArrApp; job: 'search' | 'check'; disabled: boolean; onStarted: () => unknown; size?: 'sm' }) => {
  const { success, error } = useAlerts()
  const { hasPermission } = useAuth()
  const [starting, setStarting] = useState(false)
  if (!hasPermission(job === 'search' ? 'keep_searching' : 'stuck_downloads')) return null
  const start = async () => {
    setStarting(true)
    try {
      await (job === 'search' ? searchNow : checkStuckNow)({ app_id: app.id })
      success(job === 'search' ? `Searching ${app.name} now.` : `Checking ${app.name} now.`)
      await onStarted()
    } catch (err) {
      error(`Couldn’t start: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setStarting(false)
    }
  }
  return (
    <Button variant="outline" size={size} className={cn(job === 'search' && !disabled && ARR_LOOK[app.kind].text)} disabled={disabled || starting} onClick={() => void start()}>
      {starting ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={job === 'search' ? faPlay : faRotate} />}{job === 'search' ? 'Run now' : 'Check now'}
    </Button>
  )
}

/** One line of a list: an icon, what it's about, what happened and when. On a phone what happened goes under the title. */
export const ActivityRow = ({ icon, tint, label, name, detail, note, time, timeTint }: {
  icon: IconDefinition; tint?: string; label?: string; name: string; detail?: string; note?: string; time: string; timeTint?: string
}) => (
  <li className="flex items-center gap-3 py-2.5 text-sm">
    <FontAwesomeIcon icon={icon} fixedWidth className={cn('text-xs', tint ?? 'text-muted-foreground')} title={label} />
    <div className="flex min-w-0 flex-1 flex-col gap-x-4 sm:flex-row sm:items-baseline sm:justify-between">
      <p className="min-w-0 truncate font-medium" title={detail ? `${name} ${detail}` : name}>{name}{detail ? <span className="font-normal text-muted-foreground"> {detail}</span> : null}</p>
      {note ? <p className="min-w-0 text-muted-foreground sm:max-w-1/2 sm:shrink-0 sm:truncate" title={note}>{note}</p> : null}
    </div>
    <span className={cn('min-w-16 shrink-0 text-right whitespace-nowrap tabular-nums', timeTint ?? 'text-muted-foreground')}>{time}</span>
  </li>
)

export const RowList = ({ children }: { children: ReactNode }) => <ul className="divide-y border-t">{children}</ul>

/** The heading over a day's or a problem's rows. */
export const GroupHeading = ({ children }: { children: ReactNode }) => <h3 className="pb-2 text-xs tracking-wide text-muted-foreground uppercase">{children}</h3>

export const Nothing = ({ children }: { children: ReactNode }) => <p className="py-4 text-center text-sm text-muted-foreground">{children}</p>

export const ShowMore = ({ onClick, busy, children = 'Show more' }: { onClick: () => unknown; busy?: boolean; children?: ReactNode }) => (
  <div className="flex justify-center border-t pt-3">
    <Button variant="ghost" size="sm" disabled={busy} onClick={() => void onClick()}>{busy ? <Spinner className="size-4" /> : null}{children}</Button>
  </div>
)

/** Days read Today, Yesterday or their date; today's rows say how long ago, the others their time. */
export const useDayTimes = () => {
  const { formatTimestamp } = useAccountDisplay()
  const dateOf = (ms: number) => formatTimestamp(new Date(ms).toISOString(), 'date')
  const dayOf = (at: string, now: number) => {
    const date = formatTimestamp(at, 'date')
    return date === dateOf(now) ? 'Today' : date === dateOf(now - 86_400_000) ? 'Yesterday' : date
  }
  const timeOf = (at: string, now: number) => dayOf(at, now) === 'Today' ? sinceText(at, now) : formatTimestamp(at, 'time')
  return { dayOf, timeOf }
}
