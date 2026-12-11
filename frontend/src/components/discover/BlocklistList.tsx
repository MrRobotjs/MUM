import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useAlerts } from '../../contexts/AlertContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useRequestBlocklist } from '../../hooks/useRequestBlocklist'
import { useRefreshRequests } from '../../hooks/useRequests'
import { unblockTitle, type BlockedTitle } from '../../lib/requestBlocklist'
import { appLinks } from '../../router/appLinks'
import { Poster } from '../library/LibraryOverview'
import { MediaTypeBadge } from './DiscoverPosters'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'

const BlockedRow = ({ title }: { title: BlockedTitle }) => {
  const { formatRelative } = useAccountDisplay()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [busy, setBusy] = useState(false)
  const link = appLinks.discoverTitle(title)
  const unblock = async () => {
    setBusy(true)
    try {
      await unblockTitle(title)
      success(`${title.title} can be requested again.`)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await refresh()
      setBusy(false)
    }
  }
  return (
    <li className="flex flex-col gap-4 rounded-xl border bg-surface p-4 shadow-sm sm:flex-row sm:items-center">
      <div className="flex min-w-0 flex-1 items-center gap-4">
        <Link {...link} className="shrink-0"><Poster url={title.poster_url} title={title.title} className="aspect-2/3 w-12 shadow-sm sm:w-16" /></Link>
        <div className="min-w-0 space-y-1">
          <div className="flex min-w-0 items-center gap-2">
            <MediaTypeBadge kind={title.media_type} />
            <Link {...link} className="truncate text-lg font-bold underline-offset-4 hover:underline">{title.title}{title.year ? ` (${title.year})` : ''}</Link>
          </div>
          <p className="text-sm wrap-break-word">{title.reason ?? <span className="text-muted-foreground">No reason given</span>}</p>
          <p className="text-sm text-muted-foreground">Blocked {formatRelative(title.created_at)}{title.blocked_by ? ` by ${title.blocked_by}` : ''}</p>
        </div>
      </div>
      <Button variant="outline" className="sm:self-center" disabled={busy} onClick={() => void unblock()}>{busy ? <Spinner className="size-4" /> : null}Unblock</Button>
    </li>
  )
}

/** Titles blocked from requests; block one from its title page. */
export const BlocklistList = () => {
  const { data, error, isLoading } = useRequestBlocklist()
  if (isLoading && !data) return <Skeleton className="h-24 w-full rounded-xl" />
  if (error) return <p className="text-sm text-destructive">{(error as Error).message}</p>
  if (!data || data.length === 0) {
    return <p className="text-sm text-muted-foreground">Nothing is blocked. Block a title from its page in Discover to stop it being requested.</p>
  }
  return <ul className="space-y-3">{data.map((t) => <BlockedRow key={`${t.media_type}-${t.tmdb_id}`} title={t} />)}</ul>
}
