import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faLock, faLockOpen, faTrashCan } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { useStickyIssueSidebar } from '../../hooks/useStickyIssueSidebar'
import { meTooLine, type Issue } from '../../lib/issues'
import { AccountAvatar } from '../users/AccountAvatar'
import { MeTooButton } from './IssueCard'

type IssueSidebarProps = {
  issue: Issue
  participants: string[]
  followerNames: string[]
  actions?: {
    disabled: boolean
    toggleConversationLock: () => void
    deleteIssue: () => void
  }
}

export function IssueSidebar({ issue, participants, followerNames, actions }: IssueSidebarProps) {
  const { trackRef, sidebarRef } = useStickyIssueSidebar(issue.id)
  return (
    <div ref={trackRef} className="min-w-0 lg:self-stretch">
      <aside ref={sidebarRef} aria-label="Issue details" className="divide-y divide-border border-t border-border lg:relative lg:border-t-0">
        <section className="space-y-2 py-4 text-sm lg:pt-0">
          <h2 className="font-semibold text-muted-foreground">Me too</h2>
          <p className="text-muted-foreground">{meTooLine(issue.followers) ?? 'No one has this too yet.'}</p>
          <MeTooButton issue={issue} size="sm" />
          {actions && followerNames.length > 0 ? (
            <details className="text-muted-foreground">
              <summary className="cursor-pointer">Followers</summary>
              <p className="mt-2 wrap-break-word">{followerNames.join(', ')}</p>
            </details>
          ) : null}
        </section>
        <section className="space-y-3 py-4 text-sm">
          <h2 className="font-semibold text-muted-foreground">Participants</h2>
          <ul className="flex flex-wrap gap-2">
            {participants.map((name, index) => (
              <li key={index} className="flex min-w-0 items-center gap-1.5" title={name}>
                <AccountAvatar url={null} name={name} />
                <span className="truncate">{name}</span>
              </li>
            ))}
          </ul>
        </section>
        {actions ? (
          <div className="space-y-1 py-4">
            <Button type="button" variant="ghost" size="sm" className="w-full justify-start" disabled={actions.disabled} onClick={actions.toggleConversationLock}>
              <FontAwesomeIcon icon={issue.conversation_locked ? faLockOpen : faLock} className="text-muted-foreground" />
              {issue.conversation_locked ? 'Unlock conversation' : 'Lock conversation'}
            </Button>
            <Button type="button" variant="ghost" size="sm" className="w-full justify-start text-destructive hover:text-destructive" disabled={actions.disabled} onClick={actions.deleteIssue}>
              <FontAwesomeIcon icon={faTrashCan} />
              Delete issue
            </Button>
          </div>
        ) : null}
      </aside>
    </div>
  )
}
