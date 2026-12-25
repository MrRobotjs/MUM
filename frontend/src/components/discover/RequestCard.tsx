import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { requestedSeasons, type ReviewRequest } from '../../lib/requestReview'
import { describeFollowers } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { Poster } from '../library/LibraryOverview'
import { AvatarName } from '../users/AccountAvatar'
import type { RequestDecisions } from './RequestDecisions'
import { RequestMenu } from './RequestMenu'
import { AlbumTypeBadge, FourKBadge, MediaTypeBadge } from './StatusBadges'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

/** One pending request as a card: its poster over a soft copy of itself, who asked and when, and the decision. */
export const RequestCard = ({ request, decisions, onDeleted, selection }: {
  request: ReviewRequest
  /** Null for people who may only look. */
  decisions: RequestDecisions | null
  /** Left out for people who can't delete requests. */
  onDeleted?: () => Promise<unknown>
  /** Picking it to decide on with others. */
  selection?: { checked: boolean; toggle: (on: boolean) => void }
}) => {
  const { formatRelative } = useAccountDisplay()
  const link = appLinks.requestedTitle(request)
  const busy = decisions?.busy(request)
  const detail = request.media_type === 'tv' ? requestedSeasons(request.seasons) : request.artist
  return (
    <li className={cn('relative flex min-w-0 flex-col overflow-hidden rounded-xl border bg-surface shadow-sm', selection?.checked && 'border-primary ring-1 ring-primary')}>
      <div className="relative flex flex-1 items-end gap-4 overflow-hidden p-4">
        {request.poster_url ? <img src={request.poster_url} alt="" className="absolute inset-0 h-full w-full scale-110 object-cover opacity-40 blur-2xl" /> : null}
        <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
        <Link {...link} className="relative shrink-0">
          <Poster url={request.poster_url} title={request.title} className={cn('w-24 shadow-md', request.media_type === 'album' ? 'aspect-square' : 'aspect-2/3')} />
        </Link>
        <div className="relative min-w-0 flex-1 space-y-1.5">
          <div className={cn('flex flex-wrap gap-1.5', selection && 'pr-9')}>
            {request.media_type === 'album' ? <AlbumTypeBadge type="Album" /> : <MediaTypeBadge kind={request.media_type} />}
            {request.is_4k ? <FourKBadge /> : null}
          </div>
          <Link {...link} className="line-clamp-3 text-lg leading-snug font-bold wrap-anywhere underline-offset-4 hover:underline" title={request.title}>
            {request.title}{request.year ? <span className="text-base font-normal text-muted-foreground"> ({request.year})</span> : null}
          </Link>
          {detail ? <div className="line-clamp-2 text-sm">{detail}</div> : null}
          <div className="flex flex-wrap items-center gap-x-1.5 text-sm text-muted-foreground">
            <span className="min-w-0 font-medium text-foreground"><AvatarName key={request.requested_by.uuid} url={null} name={request.requested_by.name} /></span>
            <span>· {formatRelative(request.created_at)}</span>
          </div>
          {request.followers ? <div className="text-sm text-muted-foreground">{describeFollowers(request.followers)}</div> : null}
        </div>
      </div>
      {selection ? (
        // The label makes the whole corner a target for a finger.
        <label className="absolute top-0 right-0 flex size-13 cursor-pointer items-center justify-center">
          <Checkbox className="size-5 bg-surface/80" aria-label={`Select ${request.title}`} checked={selection.checked} onCheckedChange={(on) => selection.toggle(on === true)} />
        </label>
      ) : null}
      {decisions || onDeleted ? (
        <div className="flex justify-end gap-2 px-4 pb-4">
          {decisions ? (
            <>
              <Button className="h-10 flex-1" onClick={() => decisions.approve(request)} disabled={busy}><FontAwesomeIcon icon={faCheck} />Approve</Button>
              <Button variant="outline" className="h-10 flex-1 text-destructive hover:text-destructive" onClick={() => decisions.decline(request)} disabled={busy}><FontAwesomeIcon icon={faXmark} />Decline</Button>
            </>
          ) : null}
          <RequestMenu request={request} decisions={decisions} onDeleted={onDeleted} onCard className="size-10" />
        </div>
      ) : null}
    </li>
  )
}
