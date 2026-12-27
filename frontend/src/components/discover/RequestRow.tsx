import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { ARR_APPS } from '../../lib/arrApps'
import { MEDIA_TYPE_LABELS } from '../../lib/discover'
import { requestSearchText } from '../../lib/requestsPage'
import { requestedSeasons, type ReviewRequest } from '../../lib/requestReview'
import { canWithdraw, describeDownload, describeFollowers, type MediaRequest, type NamedTitle, type RequestDownload } from '../../lib/requests'
import type { ProfileRequest } from '../../lib/profiles'
import { appLinks, appPaths } from '../../router/appLinks'
import { Poster } from '../library/LibraryOverview'
import { AccountAvatar } from '../users/AccountAvatar'
import type { RequestDecisions } from './RequestDecisions'
import { RequestMenu } from './RequestMenu'
import { RequestStatusPill } from './StatusBadges'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { cn } from '@/lib/utils'

/** How far along a sent request's download is, with a bar while it downloads. */
export const DownloadProgress = ({ download }: { download: RequestDownload }) => (
  <div className="space-y-1.5">
    <div className={download.state === 'stalled' || download.state === 'import_failed' ? 'text-status-warning' : undefined}>{describeDownload(download)}</div>
    {download.state === 'downloading' || download.state === 'stalled'
      ? <Progress value={download.percent} aria-label={`${download.percent}% downloaded`} />
      : null}
  </div>
)

/** Rows in one bordered list. They lie in columns where the list is wide enough, in two on a tablet, and stack on a phone. */
export const RowList = ({ children }: { children: ReactNode }) => (
  <div className="@container"><ul className="divide-y overflow-hidden rounded-xl border bg-surface shadow-sm">{children}</ul></div>
)

type RowTitle = NamedTitle & { title: string; year: number | null; poster_url: string | null }

/** "Show · Seasons 1, 2", with whatever else is worth saying about the title. */
const describeTitle = (title: RowTitle, seasons: number[], ...more: (string | null | false)[]) =>
  [title.media_type === 'album' ? 'Album' : MEDIA_TYPE_LABELS[title.media_type], title.artist, requestedSeasons(seasons), ...more].filter(Boolean).join(' · ')

/**
 * One title as a compact row: poster, title and a line about it, then the
 * page's own cells. The action column is as wide on every row, so the columns
 * stay in line whether or not a row has an action.
 */
export const TitleRow = ({ title, about, person, children, action, actionWidth, menu }: {
  title: RowTitle
  about: string
  person?: ReactNode
  children: ReactNode
  action?: ReactNode
  /** Tailwind width of the action column; left out when no row has an action. */
  actionWidth?: string
  menu?: ReactNode
}) => {
  const link = appLinks.requestedTitle(title)
  return (
    <li className="flex items-start gap-3 p-3 @2xl:items-center @2xl:gap-4 @2xl:px-4">
      <Link {...link} className="shrink-0">
        <Poster url={title.poster_url} title={title.title} className={cn('w-11 shadow-sm', title.media_type === 'album' ? 'aspect-square' : 'aspect-2/3')} />
      </Link>
      <div className={cn('grid min-w-0 flex-1 items-start gap-2 @2xl:items-center @2xl:gap-x-5', person ? '@lg:grid-cols-2 @lg:grid-rows-[auto_1fr] @2xl:grid-rows-none @2xl:grid-cols-[minmax(0,1.3fr)_minmax(0,0.7fr)_minmax(0,1.2fr)]' : '@lg:grid-cols-2')}>
        <div className="min-w-0 space-y-0.5">
          <Link {...link} className="line-clamp-2 leading-snug font-semibold wrap-anywhere underline-offset-4 hover:underline" title={title.title}>
            {title.title}{title.year ? <span className="font-normal text-muted-foreground"> ({title.year})</span> : null}
          </Link>
          <div className="text-sm wrap-anywhere text-muted-foreground">{about}</div>
        </div>
        {person}
        <div className={cn('min-w-0 space-y-1 text-sm wrap-anywhere', person && '@lg:col-start-2 @lg:row-span-2 @lg:row-start-1 @2xl:col-start-3 @2xl:row-span-1')}>{children}</div>
        {action ? <div className="@lg:col-start-2 @2xl:hidden">{action}</div> : null}
      </div>
      {actionWidth ? <div className={cn('hidden shrink-0 justify-end @2xl:flex', actionWidth)}>{action}</div> : null}
      {menu}
    </li>
  )
}

const Small = ({ children }: { children: ReactNode }) => <div className="text-xs text-muted-foreground">{children}</div>

/** Why a failed request has no Retry: someone requested the same again. Null when nobody did. */
export const RequestedAgain = ({ request }: { request: ReviewRequest }) => request.requested_again === null ? null : (
  <Small>
    {request.requested_again === 'pending'
      ? <>Requested again, <Link to={appPaths.requests} search={{ tab: 'pending', q: requestSearchText(request.title) }} className="text-primary hover:underline">waiting in Pending</Link></>
      : 'Requested again and already approved'}
  </Small>
)

/** A request's status with what there is to say about it next to the pill. */
const Status = ({ request, note }: { request: MediaRequest; note?: ReactNode }) => (
  <>
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1"><RequestStatusPill request={request} />{note}</div>
    {request.download ? <DownloadProgress download={request.download} /> : null}
    {request.followers ? <Small>{describeFollowers(request.followers)}</Small> : null}
  </>
)

/** Anyone's request on All requests and Failed: who asked, what happened to it, and what can be done. */
export const ReviewRow = ({ request, decisions, onDeleted }: {
  request: ReviewRequest
  /** Null for people who may only look. */
  decisions: RequestDecisions | null
  /** Left out for people who can't delete requests. */
  onDeleted?: () => Promise<unknown>
}) => {
  const { formatRelative } = useAccountDisplay()
  const { arr, searching, decided_by: decider, decided_at: decidedAt } = request
  const muted = (text: string) => <span className="text-muted-foreground">{text}</span>
  const note = request.failure ? <span className="text-destructive">{request.failure}</span>
    : request.decline_reason ? muted(`“${request.decline_reason}”`)
      : request.status === 'completed' ? muted(`Added ${formatRelative(request.updated_at)}`)
        : arr && !request.download ? muted(arr.ready ? `In ${ARR_APPS[arr.kind].name}, not in a library yet` : `Waiting for download in ${ARR_APPS[arr.kind].name}`)
          : null
  return (
    <TitleRow title={request} about={describeTitle(request, request.seasons, request.is_4k && '4K')}
      person={(
        <div className="flex min-w-0 items-center gap-2 text-sm">
          <AccountAvatar key={request.requested_by.uuid} url={null} name={request.requested_by.name} />
          <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 @2xl:block">
            <div className="truncate font-medium">{request.requested_by.name}</div>
            <div className="text-muted-foreground">{formatRelative(request.created_at)}</div>
          </div>
        </div>
      )}
      actionWidth={decisions ? 'w-20' : undefined}
      action={decisions && request.status === 'failed' && !request.requested_again ? <Button variant="outline" size="sm" onClick={() => decisions.retry(request)} disabled={decisions.busy(request)}>Retry</Button> : null}
      menu={<div className="flex w-9 shrink-0 justify-end empty:hidden @2xl:empty:flex"><RequestMenu request={request} decisions={decisions} onDeleted={onDeleted} /></div>}>
      <Status request={request} note={note} />
      <RequestedAgain request={request} />
      {searching?.still_searching ? <div className="text-xs text-status-warning">{`Still searching after 14 days${searching.keep_searching ? '' : '; Keep searching is off for this app'}`}</div> : null}
      {searching ? <Small>{`Sent ${formatRelative(searching.sent_at)}${searching.last_searched_at ? ` · searched ${searching.searches === 1 ? 'once' : `${searching.searches} times`}, last ${formatRelative(searching.last_searched_at)}` : ''}`}</Small> : null}
      {decider && decidedAt ? <Small>{`${request.status === 'declined' ? 'Declined' : 'Approved'} ${formatRelative(decidedAt)} by ${decider.name}`}</Small> : null}
    </TitleRow>
  )
}

/** One of your requests: Cancel request while yours is pending, Leave when you follow someone else's. */
export const MyRequestRow = ({ request, busy = false, onWithdraw }: {
  request: MediaRequest
  busy?: boolean
  /** Left out where the list is only for looking. */
  onWithdraw?: () => void
}) => {
  const { formatRelative } = useAccountDisplay()
  return (
    <TitleRow title={request} about={describeTitle(request, request.seasons, request.is_4k && '4K', `${request.following ? 'Following since' : 'Requested'} ${formatRelative(request.created_at)}`)}
      actionWidth={onWithdraw ? 'w-32' : undefined} action={onWithdraw && canWithdraw(request) ? <Button variant="outline" size="sm" onClick={onWithdraw} disabled={busy}>{request.following ? 'Leave' : 'Cancel request'}</Button> : null}>
      <Status request={request} note={request.decline_reason ? <span className="text-muted-foreground">“{request.decline_reason}”</span> : null} />
    </TitleRow>
  )
}

/** A request on somebody's profile: the title and how it is going, nothing more. */
export const ProfileRequestRow = ({ request, ago }: { request: ProfileRequest; ago: string }) => (
  <TitleRow title={request} about={describeTitle(request, request.seasons, `Requested ${ago.toLowerCase()}`)}><RequestStatusPill request={request} /></TitleRow>
)

/** A title and its type, for the Blocklist's rows. */
export const describeBlockedTitle = (title: RowTitle, blocked: string) => describeTitle(title, [], blocked)
