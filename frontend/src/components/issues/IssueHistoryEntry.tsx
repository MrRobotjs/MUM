import { AccountAvatar } from '../users/AccountAvatar'
import { IssueTimestamp } from './IssueTimestamp'

export function IssueHistoryEntry({ name, avatar, timestamp, created, onSelect }: {
  name: string
  avatar?: string
  timestamp: string
  created?: boolean
  onSelect: () => void
}) {
  return (
    <button type="button" onClick={onSelect}
      className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring">
      <AccountAvatar key={avatar ?? name} url={avatar ?? null} name={name} />
      <span className="min-w-0 flex-1 wrap-anywhere">{name}</span>
      <span className="shrink-0 text-xs text-muted-foreground">{created ? 'Created' : 'Edited'} <IssueTimestamp value={timestamp} /></span>
    </button>
  )
}
