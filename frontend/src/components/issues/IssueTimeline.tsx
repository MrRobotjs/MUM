import { useEffect, useRef, useState } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faEllipsis, faRotate, faArrowDownShortWide, faArrowUpShortWide, faArrowsUpDown, faArrowUpRightFromSquare, faPen } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshIssues } from '../../hooks/useIssues'
import {
  ISSUE_MENTION_PATTERN, groupIssueTimeline, editIssuePost, issueReferenceLabel, postLine, type ThreadIssue, type IssuePost, type IssueReferenceSource, type IssueProgress,
} from '../../lib/issues'
import { IssuePostHistory } from './IssuePostHistory'
import { IssueTimestamp } from './IssueTimestamp'
import { IssueReferenceIcon, IssueReplyInput } from './IssueReplyInput'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from './issueIcons'
import { timelineIconFit } from './timelineIconFit'
import { AccountAvatar } from '../../components/users/AccountAvatar'
import { accountInitial } from '../../lib/accountAvatar'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { OwnerBadge, RoleBadge } from '@/components/common/Badge'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'
import { ApiError } from '@/util/apiClient'

const TimelineIcon = ({ icon, className }: { icon: IconDefinition; className?: string }) => {
  const [fit, setFit] = useState(1)
  useEffect(() => setFit(timelineIconFit(icon)), [icon])
  return <FontAwesomeIcon icon={icon} className={`size-4! ${className ?? ''}`} style={{ transform: `scale(${fit})` }} />
}

/** A message in the thread, or a line saying who changed the status. */
const Post = ({ post, issue, connected }: { post: IssuePost; issue: ThreadIssue; connected: boolean }) => {
  return <li className="relative">
    {connected ? <span aria-hidden="true" className="absolute -top-3 left-3.5 h-3 border-l border-border" /> : null}
    {post.kind !== 'message' ? <IssueEvent post={post} /> : <IssueMessage post={post} issue={issue} />}
  </li>
}

function TimelineIssueReference({ source }: { source: IssueReferenceSource }) {
  const label = issueReferenceLabel(source)
  return <><IssueReferenceIcon issue={source} /> {source.subject === null
    ? <span>{label}</span>
    : <Link {...appLinks.issue(source.id)} className="underline underline-offset-2 hover:no-underline">{label}</Link>}</>
}

const IssueEvent = ({ post }: { post: IssuePost }) => {
  if (post.kind === 'message') return null
  const name = post.author ?? 'Someone'
  const description = postLine({ ...post, mine: false }).slice(name.length).trimStart()
  const icon = post.kind === 'mentioned' ? faArrowUpRightFromSquare : post.kind === 'reopened' ? faRotate : post.kind === 'progress' ? ISSUE_PROGRESS_ICONS[post.body as IssueProgress] ?? ISSUE_PROGRESS_ICONS.backlog : ISSUE_CLOSE_ICONS[post.kind === 'marked_duplicate' || post.kind === 'unmarked_duplicate' ? 'duplicate' : post.kind]
  const color = post.kind === 'reopened' || post.kind === 'progress' ? 'text-status-success' : post.kind === 'fixed' ? 'text-purple-500' : 'text-muted-foreground'
  let detail: React.ReactNode = description
  if (post.kind === 'duplicate' && post.duplicate_of !== null) {
    const reference = post.duplicate_status && post.duplicate_progress
      ? <TimelineIssueReference source={{ id: post.duplicate_of, visibility: post.duplicate_private ? 'private' : 'public', subject: post.duplicate_subject ?? null, status: post.duplicate_status, progress: post.duplicate_progress }} />
      : post.duplicate_private ? <span>Private Issue #{post.duplicate_of}</span> : <Link {...appLinks.issue(post.duplicate_of)} className="underline underline-offset-2 hover:no-underline">#{post.duplicate_of}</Link>
    detail = <>{description.slice(0, -String(post.duplicate_of).length - 1)}{reference}</>
  }
  if ((post.kind === 'marked_duplicate' || post.kind === 'unmarked_duplicate') && post.duplicate_source) {
    detail = <>{post.kind === 'unmarked_duplicate' ? 'unmarked' : 'marked'} <TimelineIssueReference source={post.duplicate_source} /> as a duplicate of this issue</>
  }
  if (post.kind === 'mentioned' && post.mention_source) {
    detail = <>mentioned this in <TimelineIssueReference source={post.mention_source} /></>
  }
  return <div data-issue-event className="relative flex min-h-10 items-center gap-2 text-sm text-muted-foreground">
    <span aria-hidden="true" className="absolute inset-y-0 left-3.5 border-l border-border" />
    <span className="relative flex size-7 shrink-0 items-center justify-center rounded-full bg-surface-raised"><TimelineIcon icon={icon} className={color} /></span>
    <span aria-hidden="true" className="flex size-5 shrink-0 items-center justify-center rounded-full bg-muted text-[10px] font-medium">{accountInitial(name)}</span>
    <span className="min-w-0 wrap-break-word"><span className="font-semibold text-foreground">{name}</span> {detail} · <IssueTimestamp value={post.created_at} /></span>
  </div>
}

const CollapsedEvents = ({ posts, issue }: { posts: IssuePost[]; issue: ThreadIssue }) => {
  const [expanded, setExpanded] = useState(false)
  if (expanded) return <>{posts.map(post => <Post key={post.id} post={post} issue={issue} connected />)}</>
  const name = posts[0].author ?? 'Someone'
  return <li className="relative">
    <span aria-hidden="true" className="absolute -top-3 left-3.5 h-3 border-l border-border" />
    <button type="button" onClick={() => setExpanded(true)} className="relative flex min-h-10 w-full items-center gap-2 text-left text-sm text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring">
      <span aria-hidden="true" className="absolute inset-y-0 left-3.5 border-l border-border" />
      <span className="relative flex size-7 shrink-0 items-center justify-center bg-background"><TimelineIcon icon={faArrowsUpDown} /></span>
      <span>{posts.length} earlier status {posts.length === 1 ? 'change' : 'changes'} by <span className="font-semibold">{name}</span></span>
    </button>
  </li>
}

const IssueRoleBadge = ({ children, description }: { children: string; description: string }) => (
  <span title={description} className="rounded-full bg-primary px-2 py-0.5 text-xs font-semibold text-primary-foreground">{children}</span>
)

function issueMessageBody(post: IssuePost) {
  const text = post.body ?? ''
  if (!post.mentioned_issues?.length) return text
  const issues = new Set(post.mentioned_issues)
  const parts: React.ReactNode[] = []
  let start = 0
  for (const match of text.matchAll(ISSUE_MENTION_PATTERN)) {
    const number = Number(match[0].slice(1))
    if (!issues.has(number)) continue
    parts.push(text.slice(start, match.index), <Link key={match.index} {...appLinks.issue(number)} className="text-primary underline underline-offset-2 hover:no-underline">{match[0]}</Link>)
    start = match.index + match[0].length
  }
  parts.push(text.slice(start))
  return parts
}

export const IssueMessage = ({ post, issue, opening = false }: { post: IssuePost; issue: ThreadIssue; opening?: boolean }) => {
  const { error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const menu = useRef<HTMLButtonElement>(null)
  const [draft, setDraft] = useState<{ revision: number; original: string; text: string } | null>(null)
  const [saving, setSaving] = useState(false)
  const [editError, setEditError] = useState('')
  const name = post.author ?? 'Someone'
  const editing = post.can_edit ? draft : null
  const stale = editing !== null && editing.revision !== post.revision
  const cancelEdit = () => {
    setDraft(null)
    setEditError('')
    requestAnimationFrame(() => menu.current?.focus())
  }
  const save = async () => {
    if (!editing || saving || stale || !editing.text.trim() || editing.text.trim() === editing.original) return
    setSaving(true)
    setEditError('')
    try {
      await editIssuePost(issue.id, post.id, editing.revision, editing.text)
      cancelEdit()
      void refresh().catch(() => showError('Message saved. Reload the issue to see the update.'))
    } catch (error) {
      setEditError(error instanceof Error ? error.message : 'Couldn’t save this message.')
      if (error instanceof ApiError && (error.status === 409 || error.status === 403 || error.status === 404)) {
        void refresh().catch(() => {})
      }
    } finally {
      setSaving(false)
    }
  }
  return <article data-opening-report={opening || undefined} className={cn('overflow-hidden rounded-xl border bg-surface shadow-sm', post.mine && 'border-primary/30')}>
    <div className={cn('flex flex-wrap items-center gap-2 border-b px-4 py-3 text-sm', post.mine ? 'border-primary/30 bg-primary/10 text-foreground' : 'bg-surface-raised text-muted-foreground')}>
      <AccountAvatar key={`${post.id}:${name}`} url={null} name={name} />
      <span className="font-semibold text-foreground">{name}</span>
      {post.owner ? <OwnerBadge size="xs" /> : null}
      {post.role ? <RoleBadge role={post.role} kind="user" size="xs" /> : null}
      {post.reporter ? <IssueRoleBadge description={post.mine ? 'You reported this issue.' : 'This person reported this issue.'}>Author</IssueRoleBadge> : null}
      <span>{opening ? 'reported ' : ''}<IssueTimestamp value={post.created_at} />{post.reporter && issue.anonymous && issue.can.see_anonymous_reporter ? ' (name hidden from members)' : ''}</span>
      {post.can_edit || (post.revision ?? 1) > 1 ? <div className="ml-auto flex items-center gap-1">
        {post.revision && post.revision > 1 ? <IssuePostHistory issue={issue.id} post={post.id} revision={post.revision}
          author={name} createdAt={post.created_at} lastEditor={post.last_editor ?? 'Someone'} /> : null}
        {post.can_edit && post.revision ? <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button ref={menu} type="button" variant="ghost" size="icon" className="size-8" disabled={!!editing} aria-label={opening ? 'Opening post actions' : 'Comment actions'}>
              <FontAwesomeIcon icon={faEllipsis} />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" onCloseAutoFocus={event => { if (editing) event.preventDefault() }}>
            <DropdownMenuItem onSelect={() => {
              if (!post.revision) return
              const original = post.body ?? ''
              setDraft({ revision: post.revision, original, text: original })
              setEditError('')
            }}><FontAwesomeIcon icon={faPen} />Edit</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu> : null}
      </div> : null}
    </div>
    {editing ? <form className="space-y-3 p-4" onSubmit={event => { event.preventDefault(); void save() }}>
      <IssueReplyInput issueID={issue.id} value={editing.text} disabled={saving} label={opening ? 'Edit opening post' : 'Edit comment'}
        placeholder="Write a message" autoFocus onChange={text => setDraft({ ...editing, text })} />
      {stale || editError ? <p role="alert" className="text-sm text-destructive">
        {stale ? 'This message was edited while you were working. Copy your draft, then cancel and reopen the editor to see the latest version.' : editError}
      </p> : null}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" disabled={saving} onClick={cancelEdit}>Cancel</Button>
        <Button type="submit" disabled={saving || stale || !editing.text.trim() || editing.text.trim() === editing.original}>Save changes</Button>
      </div>
    </form> : <p className="p-4 text-sm whitespace-pre-wrap wrap-break-word">{issueMessageBody(post)}</p>}
  </article>
}

/** Closes an issue as a duplicate of another; its reporter and followers then follow that one. */

/** The replies and status changes after the opening report, oldest or newest first. */
export function IssueComments({ issue, replies }: { issue: ThreadIssue; replies: IssuePost[] }) {
  const [commentOrder, setCommentOrder] = useState<'oldest' | 'newest'>('oldest')
  if (!replies.length) return null
  return (
    <section className="space-y-3" aria-label="Comments">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold">Comments</h2>
        <DropdownMenu>
          <DropdownMenuTrigger asChild><Button variant="outline" size="icon" aria-label="Sort comments"><FontAwesomeIcon icon={commentOrder === 'oldest' ? faArrowUpShortWide : faArrowDownShortWide} /></Button></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => setCommentOrder('newest')}><FontAwesomeIcon icon={faArrowDownShortWide} />Newest{commentOrder === 'newest' ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem>
            <DropdownMenuItem onSelect={() => setCommentOrder('oldest')}><FontAwesomeIcon icon={faArrowUpShortWide} />Oldest{commentOrder === 'oldest' ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <ul className="space-y-3">{groupIssueTimeline(commentOrder === 'oldest' ? replies : [...replies].reverse()).map((item, index) => item.kind === 'post' ? <Post key={item.post.id} post={item.post} issue={issue} connected={index > 0} /> : <CollapsedEvents key={`collapsed-${item.posts[0].id}-${item.posts[item.posts.length - 1].id}`} posts={item.posts} issue={issue} />)}</ul>
    </section>
  )
}
