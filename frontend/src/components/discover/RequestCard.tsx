import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { AvatarName } from '../users/AccountAvatar'
import { Poster } from '../library/LibraryOverview'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { describeDownload, type MediaRequest, type RequestDownload, type RequestStatus } from '../../lib/requests'
import type { RequestArr, RequestPerson, RequestSearching } from '../../lib/requestReview'
import { ARR_APPS } from '../../lib/arrApps'
import { appLinks } from '../../router/appLinks'
import { cn } from '@/lib/utils'
import { Progress } from '@/components/ui/progress'
import { FourKBadge, RequestStatusPill } from './StatusBadges'

const Label = ({ children }: { children: ReactNode }) => <span className="font-semibold text-muted-foreground">{children}</span>

/** How far along a sent request's download is, with a bar while it downloads. */
export const DownloadProgress = ({ download }: { download: RequestDownload }) => (
  <div className="space-y-1.5">
    <div className={download.state === 'stalled' || download.state === 'import_failed' ? 'text-status-warning' : undefined}>{describeDownload(download)}</div>
    {download.state === 'downloading' || download.state === 'stalled'
      ? <Progress value={download.percent} aria-label={`${download.percent}% downloaded`} />
      : null}
  </div>
)

/** Marks a 4K request. */

/**
 * One request as a card: poster or cover, year, title, artist and the seasons asked for; its
 * status, who asked and when; and the actions the page offers on the right.
 */
export const RequestCard = ({ request, requestedBy, decided, failure, searching, arr, actions }: {
  request: MediaRequest
  /** Who asked; left out on your own requests. */
  requestedBy?: RequestPerson
  decided?: { by: RequestPerson; at: string } | null
  /** Why sending it to the Arr app failed; administrators only. */
  failure?: string | null
  /** When it was sent and how Keep searching has looked for it since; administrators only. */
  searching?: RequestSearching | null
  /** Whether the Arr app has the files; administrators only. */
  arr?: RequestArr | null
  actions?: ReactNode
}) => {
  const { formatRelative } = useAccountDisplay()
  const arrName = arr ? ARR_APPS[arr.kind].name : ''
  const link = appLinks.requestedTitle(request)
  return (
    <li className="flex flex-col gap-4 rounded-xl border bg-surface p-4 shadow-sm lg:flex-row lg:items-center">
      <div className="flex min-w-0 flex-1 items-center gap-4">
        <Link {...link} className="shrink-0">
          <Poster url={request.poster_url} title={request.title} className={cn('w-12 shadow-sm sm:w-16', request.media_type === 'album' ? 'aspect-square' : 'aspect-2/3')} />
        </Link>
        <div className="min-w-0 space-y-1">
          {request.year ? <div className="text-xs font-medium text-muted-foreground">{request.year}</div> : null}
          <Link {...link} className="block truncate text-lg font-bold underline-offset-4 hover:underline" title={request.title}>{request.title}</Link>
          {request.artist ? <div className="truncate text-sm text-muted-foreground">{request.artist}</div> : null}
          {request.media_type === 'tv' && request.seasons.length ? (
            <div className="flex flex-wrap items-center gap-1.5 text-sm">
              <Label>Seasons</Label>
              {request.seasons.map((n) => (
                <span key={n} className="flex h-6 min-w-6 items-center justify-center rounded-full bg-primary px-1.5 text-xs font-semibold text-primary-foreground">
                  {n === 0 ? 'Specials' : n}
                </span>
              ))}
            </div>
          ) : null}
        </div>
      </div>
      <div className="min-w-0 space-y-1.5 text-sm lg:w-96">
        <div className="flex items-center gap-2">
          <Label>Status</Label><RequestStatusPill status={request.status} />
          {request.is_4k ? <FourKBadge /> : null}
        </div>
        <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
          <Label>{request.following ? 'Following since' : 'Requested'}</Label>
          <span>{formatRelative(request.created_at)}</span>
          {requestedBy ? <>by <AvatarName key={requestedBy.uuid} url={null} name={requestedBy.name} /></> : null}
        </div>
        {decided ? (
          <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
            <Label>{request.status === 'declined' ? 'Declined' : 'Approved'}</Label>
            <span>{formatRelative(decided.at)}</span>
            by <AvatarName key={decided.by.uuid} url={null} name={decided.by.name} />
          </div>
        ) : null}
        {request.followers ? <div className="text-muted-foreground">{request.followers === 1 ? '1 more person wants it' : `${request.followers} more people want it`}</div> : null}
        {request.decline_reason ? <div className="text-muted-foreground">“{request.decline_reason}”</div> : null}
        {failure ? <div className="text-destructive">{failure}</div> : null}
        {request.download ? <DownloadProgress download={request.download} /> : null}
        {searching ? (
          <>
            <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
              <Label>Sent</Label>
              <span>{formatRelative(searching.sent_at)}</span>
              {searching.last_searched_at
                ? <span className="text-muted-foreground">· searched {searching.searches === 1 ? 'once' : `${searching.searches} times`}, last {formatRelative(searching.last_searched_at)}</span>
                : null}
            </div>
            {arr && !request.download ? (
              <div className={arr.ready ? undefined : 'text-muted-foreground'}>
                {arr.ready ? <>Downloaded in {arrName}</> : <>Waiting for download in {arrName}</>}
              </div>
            ) : null}
            {searching.still_searching ? (
              <div className="text-status-warning">
                Still searching after 14 days{searching.keep_searching ? '' : '; Keep searching is off for this app'}
              </div>
            ) : null}
          </>
        ) : null}
      </div>
      {actions ? <div className="grid gap-2 sm:grid-cols-2 lg:w-64">{actions}</div> : null}
    </li>
  )
}
