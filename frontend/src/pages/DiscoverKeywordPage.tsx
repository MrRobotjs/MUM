import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation, faTag } from '@fortawesome/free-solid-svg-icons'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { DiscoverPagedGrid } from '../components/discover/DiscoverPagedGrid'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { useDiscoverKeyword } from '../hooks/useDiscover'
import type { DiscoverMediaType } from '../lib/discover'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

const TYPE_LABELS: Record<DiscoverMediaType, string> = { movie: 'Movies', tv: 'TV Shows' }

/** Every movie or show TMDB tags with one keyword, most popular first. */
export const DiscoverKeywordPage = () => {
  const { keywordId } = useParams({ strict: false }) as { keywordId?: string }
  const { type = 'movie' } = useSearch({ strict: false }) as { type?: DiscoverMediaType }
  const navigate = useNavigate()
  const id = Number(keywordId)
  const valid = Number.isSafeInteger(id) && id > 0 && id <= 2147483648
  const { keyword, titles, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverKeyword(valid ? id : null, type)
  const name = keyword ? keyword.name.charAt(0).toUpperCase() + keyword.name.slice(1) : null
  useBreadcrumbNames({ title: name ?? undefined })

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      {!valid || (error && !titles?.length) ? (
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
            <Tabs value={type} onValueChange={(next) => navigate({ ...appLinks.discoverKeyword(id, next as DiscoverMediaType), state: true, replace: true })}>
              <TabsList>
                <TabsTrigger value="movie">Movies</TabsTrigger>
                <TabsTrigger value="tv">TV Shows</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>
          <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry}
            empty={`No ${type === 'tv' ? 'TV shows' : 'movies'} have this tag.`} />
          <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
        </>
      )}
    </div>
  )
}

export default DiscoverKeywordPage
