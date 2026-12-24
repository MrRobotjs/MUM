import { ELIGIBLE_TEXT, LIBRARY_PARTS, overviewCount, type OverviewLibrary } from '../../lib/arrAppsOverview'
import { Card, CardContent } from '@/components/ui/card'
import { cn } from '@/lib/utils'

const PART_COLOURS: Record<(typeof LIBRARY_PARTS)[number]['key'], string> = {
  eligible: 'bg-emerald-500',
  missing_cooldown: 'bg-sky-500',
  cutoff_cooldown: 'bg-amber-500',
  upgrade_cooldown: 'bg-violet-500',
  unreleased: 'bg-muted-foreground/40',
}

/**
 * Library health over every app: how many wanted titles could be searched
 * now, how many wait in a cooldown and how many aren't out yet, as one
 * stacked bar across the page with its legend.
 */
export const ArrAppsLibraryHealth = ({ library }: { library: OverviewLibrary }) => (
  <Card>
    <CardContent className="space-y-4">
      <h2 className="text-xs tracking-wide text-muted-foreground uppercase">Library health · {overviewCount(library.tracked)} titles tracked</h2>
      <LibraryBar library={library} />
    </CardContent>
  </Card>
)

/** The figures, stacked bar and legend of a library's health, over every app or for one. */
export const LibraryBar = ({ library }: { library: OverviewLibrary }) => (
  <>
    <div className="flex flex-wrap items-baseline gap-x-8 gap-y-2">
      {([['eligible', library.eligible, ELIGIBLE_TEXT], ['waiting', library.gated, ''], ['unreleased', library.unreleased, '']] as const).map(([label, value, tint]) => (
        <div key={label} className="flex items-baseline gap-2">
          <span className={cn('text-4xl font-semibold tabular-nums', tint)}>{overviewCount(value)}</span>
          <span className="text-xs tracking-wide text-muted-foreground uppercase">{label}</span>
        </div>
      ))}
    </div>
    <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-muted" role="img"
      aria-label={LIBRARY_PARTS.map((p) => `${library[p.key]} ${p.label}`).join(', ')}>
      {library.tracked > 0 ? LIBRARY_PARTS.map((p) => library[p.key] > 0 ? (
        <div key={p.key} className={cn('h-full', PART_COLOURS[p.key])} style={{ width: `${(library[p.key] / library.tracked) * 100}%` }} />
      ) : null) : null}
    </div>
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
      {LIBRARY_PARTS.map((p) => (
        <li key={p.key} className="inline-flex items-center gap-1.5"><span className={cn('size-2 rounded-sm', PART_COLOURS[p.key])} />{library[p.key]} {p.label}</li>
      ))}
    </ul>
  </>
)

export default ArrAppsLibraryHealth
