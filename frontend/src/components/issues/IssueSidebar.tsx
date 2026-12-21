import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faLock, faLockOpen, faTrashCan } from '@fortawesome/free-solid-svg-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useStickyIssueSidebar } from '../../hooks/useStickyIssueSidebar'
import type { Issue, IssueParticipant } from '../../lib/issues'
import { AccountAvatar } from '../users/AccountAvatar'
import { MeTooButton } from './IssueCard'

type IssueSidebarProps = {
  issue: Issue
  participants: IssueParticipant[]
  followerNames: string[]
  anonymousFollowers: number
  actions?: {
    disabled: boolean
    toggleConversationLock?: () => void
    deleteIssue?: () => void
  }
}

function IssuePeople({ people, anonymousCount = 0 }: { people: IssueParticipant[]; anonymousCount?: number }) {
  if (people.length === 0 && anonymousCount === 0) return null
  return (
    <ul className="flex flex-wrap gap-2">
      {people.map(({ name }, index) => (
        <li key={index} className="flex min-w-0 items-center gap-1.5" title={name}>
          <AccountAvatar url={null} name={name} />
          <span className="truncate">{name}</span>
        </li>
      ))}
      {anonymousCount > 0 ? (
        <li className="flex min-w-0 items-center gap-1.5">
          <span className="account-avatar w-auto! min-w-6 px-1" aria-hidden="true">{anonymousCount}</span>
          <span className="truncate">Anonymous<span className="sr-only">, {anonymousCount} {anonymousCount === 1 ? 'follower' : 'followers'}</span></span>
        </li>
      ) : null}
    </ul>
  )
}

export function IssueSidebar({ issue, participants, followerNames, anonymousFollowers, actions }: IssueSidebarProps) {
  const { trackRef, sidebarRef } = useStickyIssueSidebar(issue.id)
  return (
    <div ref={trackRef} className="min-w-0 lg:self-stretch">
      <aside ref={sidebarRef} aria-label="Issue details" className="divide-y divide-border border-t border-border lg:relative lg:border-t-0">
        <section className="space-y-3 py-4 text-sm lg:pt-0">
          <h2 className="flex items-center gap-2 font-semibold text-muted-foreground">
            Me too<Badge variant="secondary">{issue.followers}</Badge>
          </h2>
          <IssuePeople people={followerNames.map(name => ({ name }))} anonymousCount={anonymousFollowers} />
          <MeTooButton issue={issue} size="sm" />
        </section>
        <section className="space-y-3 py-4 text-sm">
          <h2 className="flex items-center gap-2 font-semibold text-muted-foreground">
            Participants<Badge variant="secondary">{participants.length}</Badge>
          </h2>
          <IssuePeople people={participants} />
        </section>
        {actions ? (
          <div className="space-y-1 py-4">
            {actions.toggleConversationLock ? <Button type="button" variant="ghost" size="sm" className="w-full justify-start" disabled={actions.disabled} onClick={actions.toggleConversationLock}>
              <FontAwesomeIcon icon={issue.conversation_locked ? faLockOpen : faLock} className="text-muted-foreground" />
              {issue.conversation_locked ? 'Unlock conversation' : 'Lock conversation'}
            </Button> : null}
            {actions.deleteIssue ? <Button type="button" variant="ghost" size="sm" className="w-full justify-start text-destructive hover:text-destructive" disabled={actions.disabled} onClick={actions.deleteIssue}>
              <FontAwesomeIcon icon={faTrashCan} />
              Delete issue
            </Button> : null}
          </div>
        ) : null}
      </aside>
    </div>
  )
}
