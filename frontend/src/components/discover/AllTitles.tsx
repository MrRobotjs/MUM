import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { DiscoverPagedGrid } from './DiscoverPagedGrid'
import { useDiscoverBrowse } from '../../hooks/useDiscover'
import type { DiscoverBrowseQuery, DiscoverMediaType } from '../../lib/discover'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

/** Every movie or TV show that matches, loading on as the end comes near. `name` is what the list is called when it can't be shown. */
export const AllTitles = ({ type, query, name, empty }: { type: DiscoverMediaType; query: DiscoverBrowseQuery; name: string; empty: string }) => {
  const { titles, error, loading, loadingMore, hasMore, loadMore, retry } = useDiscoverBrowse(type, query)
  if (error && !titles?.length) {
    return (
      <Alert variant="destructive">
        <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
        <AlertTitle>{name} can’t be shown</AlertTitle>
        <AlertDescription>{(error as Error).message}</AlertDescription>
      </Alert>
    )
  }
  return <DiscoverPagedGrid titles={titles} loading={loading} loadingMore={loadingMore} hasMore={hasMore} loadMore={loadMore} error={error} retry={retry} empty={empty} />
}
