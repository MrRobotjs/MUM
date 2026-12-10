import { Link, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { DISCOVER_LIST_ICONS, DiscoverPagedGrid } from '../components/discover/DiscoverPagedGrid'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { useDiscoverListPages } from '../hooks/useDiscover'
import { discoverListTitle, type DiscoverListId } from '../lib/discover'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

/** One Discover row's whole list (Trending, Popular movies, …), loading more on scroll. */
export const DiscoverListPage = () => {
  const { listId = '' } = useParams({ strict: false }) as { listId?: string }
  const title = discoverListTitle(listId)
  const list = title ? listId as DiscoverListId : null
  const { titles, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverListPages(list)

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      {!list || (error && !titles?.length) ? (
        <div className="space-y-4">
          <Button variant="ghost" size="sm" asChild><Link to={appPaths.discover}><FontAwesomeIcon icon={faArrowLeft} />Discover</Link></Button>
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertTitle>This list can’t be shown</AlertTitle>
            <AlertDescription>{error ? (error as Error).message : 'There is no such list.'}</AlertDescription>
          </Alert>
        </div>
      ) : (
        <>
          <h1 className="flex min-w-0 items-center gap-3 text-2xl font-bold wrap-break-word sm:text-3xl">
            <FontAwesomeIcon icon={DISCOVER_LIST_ICONS[list]} className="size-5 text-muted-foreground" />{title}
          </h1>
          <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} empty="TMDB lists nothing here right now." />
          <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
        </>
      )}
    </div>
  )
}

export default DiscoverListPage
