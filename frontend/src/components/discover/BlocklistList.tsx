import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useRequestBlocklist } from '../../hooks/useRequestBlocklist'
import { filterBlocklist, unblockPath, type BlockedTitle } from '../../lib/requestBlocklist'
import type { RequestFilters } from '../../lib/requests'
import { useUnblockTitle } from './BlockTitleDialog'
import { EmptyRequests, RequestListError, RowSkeletons } from './RequestListState'
import { RowList, TitleRow, describeBlockedTitle } from './RequestRow'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

const BlockedRow = ({ title }: { title: BlockedTitle }) => {
  const { formatRelative } = useAccountDisplay()
  const { unblock, unblocking } = useUnblockTitle()
  return (
    <TitleRow title={title} about={describeBlockedTitle(title, `Blocked ${formatRelative(title.created_at)}${title.blocked_by ? ` by ${title.blocked_by}` : ''}`)}
      actionWidth="w-28" action={<Button variant="outline" size="sm" disabled={unblocking} onClick={() => void unblock(title)}>{unblocking ? <Spinner className="size-4" /> : null}Unblock</Button>}>
      {title.reason ? `“${title.reason}”` : <span className="text-muted-foreground">No reason given</span>}
    </TitleRow>
  )
}

/** Titles blocked from requests; block one from its title page. */
export const BlocklistList = ({ filters }: { filters: RequestFilters }) => {
  const { data, error, isLoading } = useRequestBlocklist()
  if (isLoading && !data) return <RowSkeletons />
  if (error) return <RequestListError error={error} />
  const titles = filterBlocklist(data ?? [], filters)
  if (titles.length === 0) return <EmptyRequests filters={filters}>Nothing is blocked. Block a title from its page in Discover to stop it being requested.</EmptyRequests>
  return <RowList>{titles.map((t) => <BlockedRow key={unblockPath(t)} title={t} />)}</RowList>
}
