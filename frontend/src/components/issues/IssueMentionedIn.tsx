import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronRight } from '@fortawesome/free-solid-svg-icons'
import { issueReferenceLabel, type IssuePost } from '../../lib/issues'
import { appLinks } from '../../router/appLinks'
import { IssueReferenceIcon } from './IssueReplyInput'
import { IssueTimestamp } from './IssueTimestamp'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'

const mentionsPerPage = 10
const mentionRow = 'flex items-center gap-2 px-4 py-2.5 text-sm'

export function IssueMentionedIn({ posts }: { posts: IssuePost[] }) {
  const [limit, setLimit] = useState(mentionsPerPage)
  const seen = new Set<number>()
  const mentions = [...posts].reverse().flatMap(post => {
    const source = post.mention_source
    if (post.kind !== 'mentioned' || !source || seen.has(source.id)) return []
    seen.add(source.id)
    return [{ source, date: post.created_at }]
  })
  if (!mentions.length) return null

  return (
    <Collapsible className="overflow-hidden rounded-xl border bg-surface">
      <CollapsibleTrigger className="group flex w-full items-center gap-2 px-4 py-3 text-left text-sm font-semibold hover:bg-muted/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring">
        <FontAwesomeIcon icon={faChevronRight} className="size-3 text-muted-foreground group-data-[state=open]:rotate-90" />
        Mentioned in<Badge variant="secondary">{mentions.length > mentionsPerPage ? `${mentionsPerPage}+` : mentions.length}</Badge>
      </CollapsibleTrigger>
      <CollapsibleContent className="border-t">
        <ul className="divide-y divide-border">
          {mentions.slice(0, limit).map(({ source, date }) => {
            const details = <>
              <IssueReferenceIcon issue={source} />
              <span className="min-w-0 flex-1 wrap-anywhere">{source.subject === null ? issueReferenceLabel(source) : <>{source.subject} <span className="text-muted-foreground">#{source.id}</span></>}</span>
              <span className="shrink-0 text-xs text-muted-foreground"><IssueTimestamp value={date} /></span>
            </>
            return <li key={source.id}>{source.subject === null
              ? <div className={mentionRow}>{details}</div>
              : <Link {...appLinks.issue(source.id)} className={`${mentionRow} hover:bg-muted/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring`}>{details}</Link>}</li>
          })}
        </ul>
        {mentions.length > limit ? <div className="border-t px-4 py-3">
          <Button type="button" variant="outline" size="sm" onClick={() => setLimit(shown => shown + mentionsPerPage)}>Load more mentions</Button>
        </div> : null}
      </CollapsibleContent>
    </Collapsible>
  )
}
