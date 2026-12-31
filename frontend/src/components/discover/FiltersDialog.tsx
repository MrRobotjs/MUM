import { useState, type ReactNode } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFilter } from '@fortawesome/free-solid-svg-icons'
import { activeFiltersLabel } from '../../lib/activeFilters'
import { FilterSection } from './FilterParts'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { scrollRowFade, useScrollRow } from '@/hooks/useScrollRow'
import { cn } from '@/lib/utils'

export type FilterTab = {
  id: string
  label: string
  icon: IconDefinition
  /** What is picked in it, in a few words. */
  summary?: string
  /** Something in it was changed from the usual, which marks it with a dot. */
  on: boolean
  content: ReactNode
}

/**
 * A Discover page's sort and filters, one tab at a time: a list on the left,
 * or a row of badges above it on a phone,
 * which scrolls sideways. Picks are a draft until Show Results.
 */
export const FiltersDialog = ({ open, onOpenChange, tabs, active, onClear, onApply }: {
  open: boolean; onOpenChange: (open: boolean) => void; tabs: FilterTab[]
  /** How many filters are on; the sort isn't one. */
  active: number
  onClear: () => void; onApply: () => void
}) => {
  const [picked, setPicked] = useState('genres')
  const row = useScrollRow('[aria-current=true]')
  const tab = tabs.find((t) => t.id === picked) ?? tabs[0]
  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} size="lg" icon={faFilter}
      title={<span className="flex items-center gap-2">Filters{active ? <Badge aria-hidden className="min-w-5.5 px-1.5 font-semibold tabular-nums">{active}</Badge> : null}</span>}
      description={active ? activeFiltersLabel(active) : 'No filters are on'} hideDescription
      contentClassName="h-[85vh] md:h-[42rem]" bodyClassName="overflow-hidden" footerClassName="flex-row *:flex-1 sm:justify-between sm:*:flex-none"
      // Escape in an open language list closes the list, not the dialog.
      onEscapeKeyDown={(e) => { if (e.target instanceof Element && e.target.matches('[role="combobox"][aria-expanded="true"]')) e.preventDefault() }}
      footer={<>
        <Button type="button" variant="outline" onClick={onClear} disabled={active === 0}>Clear All</Button>
        <Button type="button" onClick={onApply}>Show Results</Button>
      </>}>
      <div className="flex h-full min-h-0 flex-col gap-4 md:flex-row md:gap-6">
        <nav ref={row} aria-label="Filter sections" className={cn('flex shrink-0 gap-2 overflow-x-auto p-1 [scrollbar-width:none] md:w-56 md:flex-col md:gap-1 md:overflow-x-hidden md:overflow-y-auto md:rounded-lg md:bg-muted/20 md:p-3', scrollRowFade)}>
          {tabs.map((t) => {
            const current = t.id === tab.id
            return (
              <button key={t.id} type="button" aria-current={current ? 'true' : undefined} onClick={() => setPicked(t.id)}
                className={cn('flex h-9 shrink-0 items-center gap-2 rounded-full px-3 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 md:h-auto md:min-h-12 md:gap-3 md:rounded-md md:py-1.5 md:text-left',
                  current ? 'bg-primary text-primary-foreground md:bg-muted md:text-foreground' : 'bg-muted text-foreground md:bg-transparent md:text-muted-foreground md:hover:bg-muted/60 md:hover:text-foreground')}>
                <FontAwesomeIcon icon={t.icon} className={cn('w-4 shrink-0', current && 'md:text-foreground')} />
                <span className="min-w-0 md:flex-1">
                  {t.label}
                  {t.summary ? <span className="hidden truncate text-xs font-normal text-muted-foreground md:block">{t.summary}</span> : null}
                </span>
                {t.on ? <span className={cn('size-2 shrink-0 rounded-full', current ? 'bg-primary-foreground md:bg-primary' : 'bg-primary')}><span className="sr-only">changed</span></span> : null}
              </button>
            )
          })}
        </nav>
        <div aria-hidden className="shrink-0 border-t border-border md:hidden" />
        {/* A new tab starts at its top. */}
        <div key={tab.id} className="min-h-0 min-w-0 flex-1 space-y-6 overflow-x-hidden overflow-y-auto p-1 md:pr-2">{tab.content}</div>
      </div>
    </ResponsiveDialog>
  )
}

/** The Sort tab's choices, one of them picked. */
export const SortChoices = <ID extends string>({ sorts, value, onChange }: { sorts: readonly { id: ID; label: string }[]; value: ID; onChange: (id: ID) => void }) => (
  <FilterSection title="Sort by">
    <RadioGroup aria-label="Sort by" value={value} onValueChange={(id) => onChange(id as ID)} className="grid gap-2 lg:grid-cols-2">
      {sorts.map((s) => (
        <Label key={s.id} htmlFor={`sort-${s.id}`} className={cn('min-h-11 cursor-pointer gap-3 rounded-md border px-3 font-normal transition-colors', s.id === value ? 'border-primary bg-primary/10' : 'border-border hover:bg-muted/60')}>
          <RadioGroupItem id={`sort-${s.id}`} value={s.id} />{s.label}
        </Label>
      ))}
    </RadioGroup>
  </FilterSection>
)
