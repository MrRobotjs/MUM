import { useEffect, useEffectEvent, useRef, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCalendarDays, faCircleExclamation, faFire, faStar, faTv } from '@fortawesome/free-solid-svg-icons'
import { DISCOVER_GRID, DiscoverPoster } from './DiscoverPosters'
import type { DiscoverTitle } from '../../lib/discover'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'

/** Each Discover row's icon, on its carousel and its full page. */
export const DISCOVER_LIST_ICONS = { 'trending': faFire, 'popular-movies': faStar, 'popular-tv': faTv, 'upcoming': faCalendarDays } as const

/**
 * Posters a page at a time: the next page loads as the end of the grid
 * comes near, and "Load more" does the same by hand. When a later page
 * fails, the posters stay and that page can be tried again.
 */
export const DiscoverPagedGrid = ({ titles, loading, loadingMore, hasMore, loadMore, error, retry, empty }: {
  titles: DiscoverTitle[] | undefined; loading: boolean; loadingMore: boolean; hasMore: boolean; loadMore: () => void
  error?: unknown; retry: () => void; empty: ReactNode
}) => {
  const end = useRef<HTMLDivElement>(null)
  const more = useEffectEvent(() => {
    if (hasMore && !loadingMore && !error) loadMore()
  })
  // Watching again after every page asks for the next one while the end is
  // still in view, such as on a tall screen.
  const count = titles?.length ?? 0
  useEffect(() => {
    const el = end.current
    if (!el || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) more()
    }, { rootMargin: '600px 0px' })
    observer.observe(el)
    return () => observer.disconnect()
  }, [count, loadingMore])

  if (loading || !titles) {
    return <div className={DISCOVER_GRID}>{Array.from({ length: 12 }).map((_, i) => <Skeleton key={i} className="aspect-2/3 w-full rounded-lg" />)}</div>
  }
  if (titles.length === 0) return <p className="text-sm text-muted-foreground">{empty}</p>
  return (
    <>
      <div className={DISCOVER_GRID}>
        {titles.map((t) => <DiscoverPoster key={`${t.media_type}-${t.tmdb_id}`} title={t} />)}
      </div>
      {error ? (
        <div className="flex flex-col items-center gap-2 text-center">
          <p className="flex items-center gap-2 text-sm text-destructive">
            <FontAwesomeIcon icon={faCircleExclamation} />{error instanceof Error ? error.message : 'The next page can’t be loaded.'}
          </p>
          <Button variant="outline" onClick={retry} disabled={loadingMore}>{loadingMore ? <Spinner className="size-4" /> : null}Try again</Button>
        </div>
      ) : hasMore ? (
        <div ref={end} className="flex justify-center">
          <Button variant="outline" onClick={loadMore} disabled={loadingMore}>{loadingMore ? <Spinner className="size-4" /> : null}Load more</Button>
        </div>
      ) : null}
    </>
  )
}
