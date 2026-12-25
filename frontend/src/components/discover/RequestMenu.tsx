import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faEllipsis, faSliders, faTrash, faXmark } from '@fortawesome/free-solid-svg-icons'
import type { ReviewRequest } from '../../lib/requestReview'
import { DeleteRequestDialog } from './DeleteRequestButton'
import type { RequestDecisions } from './RequestDecisions'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

/**
 * What else can be done with a request, behind its "⋯" button. A card shows
 * Approve and Decline itself, so there they are left out. Nothing is drawn
 * when nothing can be done.
 */
export const RequestMenu = ({ request, decisions, onDeleted, onCard, className }: {
  request: ReviewRequest
  /** Null for people who may only look. */
  decisions: RequestDecisions | null
  /** Left out for people who can't delete requests. */
  onDeleted?: () => Promise<unknown>
  onCard?: boolean
  className?: string
}) => {
  const [deleting, setDeleting] = useState(false)
  const pending = decisions !== null && request.status === 'pending'
  const declinable = decisions !== null && !onCard && (pending || request.status === 'failed')
  if (!pending && !declinable && !onDeleted) return null
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant={onCard ? 'outline' : 'ghost'} size="icon" className={className} aria-label={`More for ${request.title}`} disabled={decisions?.busy(request)}><FontAwesomeIcon icon={faEllipsis} /></Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {pending && !onCard ? <DropdownMenuItem onSelect={() => decisions.approve(request)}><FontAwesomeIcon icon={faCheck} />Approve</DropdownMenuItem> : null}
          {pending ? <DropdownMenuItem onSelect={() => decisions.approveWithOptions(request)}><FontAwesomeIcon icon={faSliders} />Approve with options…</DropdownMenuItem> : null}
          {declinable ? <DropdownMenuItem variant="destructive" onSelect={() => decisions.decline(request)}><FontAwesomeIcon icon={faXmark} />Decline…</DropdownMenuItem> : null}
          {onDeleted ? (
            <>
              {pending || declinable ? <DropdownMenuSeparator /> : null}
              <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(true)}><FontAwesomeIcon icon={faTrash} />Delete request…</DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      {deleting ? <DeleteRequestDialog request={request} onChanged={onDeleted} close={() => setDeleting(false)} /> : null}
    </>
  )
}
