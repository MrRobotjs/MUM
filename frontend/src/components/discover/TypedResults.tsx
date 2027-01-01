import type { ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { DiscoverPagedGrid } from './DiscoverPagedGrid'
import { useDiscoverSearchPages } from '../../hooks/useDiscover'
import type { TypedSearch } from '../../hooks/useTypedSearch'
import { countActiveFilters, searchableFilters, type DiscoverBrowseQuery, type DiscoverMediaType } from '../../lib/discover'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/** Where to look when nothing is found. */
type Elsewhere = { label: string; open: () => void }

export const TMDBNotice = () => <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>

// TMDB's search answers in pages of this many.
const SEARCH_PAGE = 20

/** What a search finds among the page's movies or TV shows, narrowed by the filters it can use. */
const FoundTitles = ({ type, q, filters, within, elsewhere }: { type: DiscoverMediaType; q: string; filters: DiscoverBrowseQuery; within?: string; elsewhere?: Elsewhere }) => {
  const { titles, few, searchedPages, source, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverSearchPages(q, type, filters)
  const nothing = !countActiveFilters(filters) ? `Nothing found for “${q}”.` : (
    <span className="flex flex-col items-start gap-3">
      {hasMore ? `None of the ${searchedPages * SEARCH_PAGE} closest results for “${q}” ${within ? `are ${within}` : 'match your filters'}.` : `Nothing found for “${q}” ${within ? `in ${within}` : 'with your filters'}.`}
      <span className="flex flex-wrap gap-2">
        {elsewhere ? <Button variant="outline" onClick={elsewhere.open}>{elsewhere.label}</Button> : null}
        {hasMore ? <Button variant="outline" onClick={error ? retry : loadMore} disabled={loadingMore}>{loadingMore ? <Spinner className="size-4" /> : null}Keep looking</Button> : null}
      </span>
      {error ? <span className="text-destructive">{(error as Error).message}</span> : null}
    </span>
  )
  return (
    <>
      {error && !loading && !titles ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Search failed</AlertTitle>
          <AlertDescription>
            {(error as Error).message}
            <Button variant="outline" size="sm" className="mt-2" onClick={retry}>Try again</Button>
          </AlertDescription>
        </Alert>
      ) : (
        <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} byHand={few} empty={nothing} />
      )}
      {source === 'tmdb' ? <TMDBNotice /> : null}
      {source === 'arr' ? <p className="border-t pt-4 text-xs text-muted-foreground">These come from your Arr apps because TMDB isn’t available.</p> : null}
    </>
  )
}

/**
 * What was typed on Movies, TV Shows or a genre's page: what was understood,
 * then what it finds, or the page's own content for a description. `within`
 * names the genre when only one is searched.
 */
export const TypedResults = ({ type, typed, within, elsewhere, onExact, children }: {
  type: DiscoverMediaType; typed: TypedSearch; within?: string; elsewhere?: Elsewhere; onExact: () => void; children: ReactNode
}) => (
  <>
    {typed.understood ? (
      <p role="status" className="text-sm text-muted-foreground">
        Understood as {typed.understood.name ? `“${typed.understood.name}”, ` : ''}{typed.understood.parts.join(', ')}.{' '}
        <button type="button" className="font-medium text-foreground underline underline-offset-4" onClick={onExact}>Search for these exact words</button>
      </p>
    ) : null}
    {typed.name ? <FoundTitles type={type} q={typed.name} filters={searchableFilters(typed.filters)} within={within} elsewhere={elsewhere} />
      : typed.lookingUp ? <DiscoverPagedGrid titles={undefined} loading loadingMore={false} hasMore={false} loadMore={() => {}} retry={() => {}} empty={null} />
      : children}
  </>
)
