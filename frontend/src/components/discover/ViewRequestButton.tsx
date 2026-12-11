import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faChevronDown, faEye, faXmark } from '@fortawesome/free-solid-svg-icons'
import type { RequestDecisions } from './RequestDecisions'
import { decisionLabel, type ReviewRequest } from '../../lib/requestReview'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

/**
 * View Request: opens the title's Manage panel, with a menu to approve or
 * decline its pending requests (standard and 4K both, when both wait).
 */
export const ViewRequestButton = ({ pending, decisions, onView }: { pending: ReviewRequest[]; decisions: RequestDecisions; onView: () => void }) => {
  const both = pending.length > 1
  const busy = pending.some(decisions.busy)
  return (
    <div className="flex">
      <Button className="rounded-r-none" onClick={onView}><FontAwesomeIcon icon={faEye} />View Request</Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button className="rounded-l-none border-l border-primary-foreground/20 px-2.5" aria-label="Approve or decline" disabled={busy}><FontAwesomeIcon icon={faChevronDown} /></Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {pending.map((r) => (
            <DropdownMenuItem key={`approve-${r.id}`} onSelect={() => decisions.approve(r)}><FontAwesomeIcon icon={faCheck} />{decisionLabel('Approve', r, both)}</DropdownMenuItem>
          ))}
          {pending.map((r) => (
            <DropdownMenuItem key={`decline-${r.id}`} onSelect={() => decisions.decline(r)}><FontAwesomeIcon icon={faXmark} />{decisionLabel('Decline', r, both)}</DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}
