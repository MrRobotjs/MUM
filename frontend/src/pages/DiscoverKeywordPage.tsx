import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation, faTag } from '@fortawesome/free-solid-svg-icons'
import { DISCOVER_GRID, DiscoverPoster } from '../components/discover/DiscoverPosters'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { useDiscoverKeyword } from '../hooks/useDiscover'
import type { DiscoverMediaType } from '../lib/discover'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

const TYPE_LABELS: Record<DiscoverMediaType, string> = { movie: 'Movies', tv: 'Shows' }

/** Every movie or show TMDB tags with one keyword, most popular first. */
export const DiscoverKeywordPage = () => {
  const { keywordId } = useParams({ strict: false }) as { keywordId?: string }
  const { type = 'movie' } = useSearch({ strict: false }) as { type?: DiscoverMediaType }
  const navigate = useNavigate()
  const id = Number(keywordId)
  const valid = Number.isSafeInteger(id) && id > 0 && id <= 2147483648
  const { keyword, titles, error, loading, loadingMore, hasMore, loadMore } = useDiscoverKeyword(valid ? id : null, type)
  const name = keyword ? keyword.name.charAt(0).toUpperCase() + keyword.name.slice(1) : null

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      {!valid || error ? (
        <div className="space-y-4">
          <Button variant="ghost" size="sm" asChild><Link to={appPaths.discover}><FontAwesomeIcon icon={faArrowLeft} />Discover</Link></Button>
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertTitle>This tag can’t be shown</AlertTitle>
            <AlertDescription>{error ? (error as Error).message : 'There is no such tag.'}</AlertDescription>
          </Alert>
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            {name ? (
              <h1 className="flex min-w-0 items-center gap-3 text-2xl font-bold wrap-break-word sm:text-3xl">
                <FontAwesomeIcon icon={faTag} className="size-5 text-muted-foreground" />{name} {TYPE_LABELS[type]}
              </h1>
            ) : <Skeleton className="h-9 w-64" />}
            <Tabs value={type} onValueChange={(next) => navigate({ ...appLinks.discoverKeyword(id, next as DiscoverMediaType), replace: true })}>
              <TabsList>
                <TabsTrigger value="movie">Movies</TabsTrigger>
                <TabsTrigger value="tv">Shows</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>
          {loading || !titles ? (
            <div className={DISCOVER_GRID}>{Array.from({ length: 12 }).map((_, i) => <Skeleton key={i} className="aspect-2/3 w-full rounded-lg" />)}</div>
          ) : titles.length ? (
            <>
              <div className={DISCOVER_GRID}>
                {titles.map((t) => <DiscoverPoster key={`${t.media_type}-${t.tmdb_id}`} title={t} />)}
              </div>
              {hasMore ? (
                <div className="flex justify-center">
                  <Button variant="outline" onClick={loadMore} disabled={loadingMore}>{loadingMore ? <Spinner className="size-4" /> : null}Load more</Button>
                </div>
              ) : null}
            </>
          ) : <p className="text-sm text-muted-foreground">No {TYPE_LABELS[type].toLowerCase()} have this tag.</p>}
          <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
        </>
      )}
    </div>
  )
}

export default DiscoverKeywordPage
