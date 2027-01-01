import { useId, type ReactNode } from 'react'
import { Link, type LinkProps } from '@tanstack/react-router'
import { ScrollButtons } from '../common/ScrollButtons'
import { useCarousel } from '../../hooks/useCarousel'
import { scrollRowFade } from '../../hooks/useScrollRow'
import { DISCOVER_ROW_ITEM } from './DiscoverPosters'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

/** A named row that scrolls sideways on the page itself, with a link to everything in it when there is a page for that. */
export const DiscoverRow = ({ title, description, all, children }: { title: string; description?: string; all?: Pick<LinkProps, 'to' | 'search'>; children: ReactNode }) => {
  const heading = useId()
  const { row, edges, measure, scroll } = useCarousel(children)
  return (
    <section aria-labelledby={heading}>
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h2 id={heading} className="text-xl font-semibold">{title}</h2>
          {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {all ? <Button variant="ghost" asChild><Link {...all} aria-label={`See all: ${title}`}>See all</Link></Button> : null}
          <ScrollButtons label={title.toLowerCase()} edges={edges} scroll={scroll} />
        </div>
      </div>
      <div ref={row} data-more={edges} onScroll={measure} className={cn('-mx-2 flex snap-x snap-proximity scroll-px-2 gap-3 overflow-x-auto overflow-y-hidden scroll-smooth px-2 py-4 [scrollbar-width:none] motion-reduce:scroll-auto', scrollRowFade)}>{children}</div>
    </section>
  )
}

/** Holds the place of a row of posters, or square covers, still being loaded. */
export const LoadingRow = ({ square }: { square?: boolean }) => (
  <div className="space-y-4" aria-hidden>
    <Skeleton className="h-7 w-48" />
    <div className="flex gap-3 overflow-hidden">{Array.from({ length: 10 }, (_, i) => <Skeleton key={i} className={cn(DISCOVER_ROW_ITEM, 'rounded-lg', square ? 'aspect-square' : 'aspect-2/3')} />)}</div>
  </div>
)
