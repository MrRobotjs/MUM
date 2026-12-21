import { useEffect, useRef, useState } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { Link, useParams, useRouter } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faChevronDown, faCircleExclamation, faEllipsis, faRotate, faArrowDownShortWide, faArrowUpShortWide, faArrowsUpDown, faArrowUpRightFromSquare, faLock, faPen, faClone, faTrash } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../contexts/AlertContext'
import { useAuth } from '../contexts/AuthContext'
import { useIssueThread, useRefreshIssues } from '../hooks/useIssues'
import {
  ISSUE_KINDS, ISSUE_PROGRESS, ISSUE_MENTION_PATTERN, issueWhere, issueCloseLabel, groupIssueTimeline, setIssueProgress, canChangeVisibility, canCloseAsDuplicate, closeAsDuplicate, deleteIssue, editIssuePost, issueNumber, issueReferenceLabel, postLine, replyToIssue, setIssueStatus, setIssueVisibility, setIssueConversationLock,
  canEditIssue, statusActions, type Issue, type IssuePost, type IssueReferenceSource, type IssueStatus, type IssueProgress, type IssueCloseReason,
} from '../lib/issues'
import { EditIssueDialog } from '../components/issues/EditIssueDialog'
import { IssueDetailsHistory } from '../components/issues/IssueDetailsHistory'
import { IssuePicture, IssueServerBadge, IssueStatusPill, PrivateMark } from '../components/issues/IssueCard'
import { IssueSidebar } from '../components/issues/IssueSidebar'
import { IssueMentionedIn } from '../components/issues/IssueMentionedIn'
import { IssuePostHistory } from '../components/issues/IssuePostHistory'
import { IssueTimestamp } from '../components/issues/IssueTimestamp'
import { IssueReferenceIcon, IssueReplyInput } from '../components/issues/IssueReplyInput'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from '../components/issues/issueIcons'
import { timelineIconFit } from '../components/issues/timelineIconFit'
import { AccountAvatar } from '../components/users/AccountAvatar'
import { accountInitial } from '../lib/accountAvatar'
import { CardActions } from '../components/common/CardActions'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'
import { ApiError } from '@/util/apiClient'

const ACTION_DONE: Record<Exclude<IssueStatus, 'duplicate'>, string> = { open: 'Issue reopened.', fixed: 'Closed as completed.', not_planned: 'Closed as not planned.' }

const TimelineIcon = ({ icon, className }: { icon: IconDefinition; className?: string }) => {
  const [fit, setFit] = useState(1)
  useEffect(() => setFit(timelineIconFit(icon)), [icon])
  return <FontAwesomeIcon icon={icon} className={`size-4! ${className ?? ''}`} style={{ transform: `scale(${fit})` }} />
}

/** A message in the thread, or a line saying who changed the status. */
const Post = ({ post, issue, connected }: { post: IssuePost; issue: Issue; connected: boolean }) => {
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

const CollapsedEvents = ({ posts, issue }: { posts: IssuePost[]; issue: Issue }) => {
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

const IssueHeader = ({ issue, menu, reporterAvatar }: { issue: Issue; menu: React.ReactNode; reporterAvatar?: string }) => {
  const picture = <IssuePicture issue={issue} className="aspect-2/3 w-16 shadow-sm sm:w-20" />
  const link = issue.media_type && issue.tmdb_id ? appLinks.discoverTitle({ media_type: issue.media_type, tmdb_id: issue.tmdb_id }) : null
  return (
    <div className="flex items-start gap-4 border-b pb-5">
      {issue.title && issue.poster_url ? (link ? <Link {...link} className="shrink-0">{picture}</Link> : <div className="shrink-0">{picture}</div>) : null}
      <div className="min-w-0 flex-1 space-y-1.5">
        <h1 className="truncate text-xl font-bold" title={issue.subject}>{issue.subject}<span className="ml-2 text-base font-normal text-muted-foreground">#{issue.id}</span></h1>
        {link && issue.title ? <Link {...link} className="block truncate text-sm font-medium underline-offset-4 hover:underline">{issue.title}{issue.year ? ` (${issue.year})` : ''}</Link> : null}
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <IssueStatusPill status={issue.status} progress={issue.progress} duplicateOf={issue.duplicate_of} linkDuplicate />
          <Badge variant="outline">{ISSUE_KINDS[issue.kind]}</Badge>
          <IssueServerBadge issue={issue} />
          {issue.visibility === 'private' ? <PrivateMark /> : null}
        </div>
        {issueWhere(issue) ? <div className="text-sm text-muted-foreground">{issueWhere(issue)}</div> : null}
      </div>
      {menu || issue.has_details_edits ? (
        <div className="flex shrink-0 items-start gap-1">
          {issue.has_details_edits ? <IssueDetailsHistory key={issue.id} issue={issue} reporterAvatar={reporterAvatar} /> : null}
          {menu}
        </div>
      ) : null}
    </div>
  )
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

const IssueMessage = ({ post, issue, opening = false }: { post: IssuePost; issue: Issue; opening?: boolean }) => {
  const { isAdministrator } = useAuth()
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
      <AccountAvatar key={`${post.id}:${name}`} url={post.author_avatar_url ?? null} name={name} />
      <span className="font-semibold text-foreground">{name}</span>
      {post.staff ? <IssueRoleBadge description={post.mine ? 'You are a MUM administrator.' : 'This person is a MUM administrator.'}>Admin</IssueRoleBadge> : null}
      {post.reporter ? <IssueRoleBadge description={post.mine ? 'You reported this issue.' : 'This person reported this issue.'}>Author</IssueRoleBadge> : null}
      <span>{opening ? 'reported ' : ''}<IssueTimestamp value={post.created_at} />{post.reporter && issue.anonymous && (issue.mine || isAdministrator) ? ' (name hidden from members)' : ''}</span>
      {post.can_edit || (post.revision ?? 1) > 1 ? <div className="ml-auto flex items-center gap-1">
        {post.revision && post.revision > 1 ? <IssuePostHistory issue={issue.id} post={post.id} revision={post.revision}
          author={name} authorAvatar={post.author_avatar_url} createdAt={post.created_at} lastEditor={post.last_editor ?? 'Someone'} /> : null}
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
const DuplicateDialog = ({ issue, open, onOpenChange, onDone }: { issue: Issue; open: boolean; onOpenChange: (open: boolean) => void; onDone: () => Promise<unknown> }) => {
  const { success, error: showError } = useAlerts()
  const [value, setValue] = useState('')
  const [busy, setBusy] = useState(false)
  const original = issueNumber(value)
  const problem = value.trim() === '' ? null : original === null ? 'Enter an issue number, like #12.' : original === issue.id ? 'Choose another issue.' : null
  const close = async () => {
    if (original === null || problem) return
    setBusy(true)
    try {
      await closeAsDuplicate(issue, original)
      success(`Closed as a duplicate of #${original}. Its reporter and followers now follow that issue.`)
      setValue('')
      onOpenChange(false)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await onDone()
      setBusy(false)
    }
  }
  return (
    <ResponsiveDialog icon={faClone} open={open} onOpenChange={onOpenChange} title={`Close #${issue.id} as a duplicate`} bodyClassName="-m-1 p-1"
      description="The reporter and everyone who has this too will follow the other issue instead."
      footer={
        <>
          <Button variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button disabled={busy || original === null || problem !== null} onClick={() => void close()}>{busy ? <Spinner className="size-4" /> : null}Close as duplicate</Button>
        </>
      }>
      <div className="space-y-2">
        <Label htmlFor="duplicate-of">Duplicate of issue</Label>
        <Input id="duplicate-of" value={value} disabled={busy} inputMode="numeric" placeholder="#12" onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') void close() }} />
        {problem ? <p className="text-xs text-destructive">{problem}</p> : null}
      </div>
    </ResponsiveDialog>
  )
}

/** One issue and its thread: replies from the reporter, followers and administrators, and status changes. */
export const IssuePage = () => {
  const router = useRouter()
  const { issueId } = useParams({ strict: false }) as { issueId?: string }
  const id = Number(issueId)
  const valid = Number.isSafeInteger(id) && id > 0
  const { data, error, isLoading } = useIssueThread(valid ? id : null)
  const { isAdministrator } = useAuth()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [duplicating, setDuplicating] = useState(false)
  const [editingDetails, setEditingDetails] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [reopenProgress, setReopenProgress] = useState<IssueProgress>('backlog')
  const [closeReason, setCloseReason] = useState<IssueCloseReason | null>(null)
  const [commentOrder, setCommentOrder] = useState<'oldest' | 'newest'>('oldest')

  if (!valid) return <div className="space-y-4"><p className="text-sm text-muted-foreground">There is no such issue.</p></div>
  if (isLoading && !data) return <div className="space-y-4"><Skeleton className="h-28 w-full rounded-xl" /><Skeleton className="h-40 w-full rounded-xl" /></div>
  if (error || !data) {
    return (
      <div className="space-y-4">
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>This issue can’t be shown</AlertTitle>
          <AlertDescription>{error ? (error as Error).message : 'No details.'}</AlertDescription>
        </Alert>
      </div>
    )
  }

  const { issue, posts, participants, can_reopen: canReopen, follower_names: followerNames, anonymous_followers: anonymousFollowers } = data
  const opening = posts[0]?.kind === 'message' ? posts[0] : null
  const replies = opening ? posts.slice(1) : posts
  const actions = statusActions(issue, isAdministrator, canReopen)

  const run = async (action: () => Promise<void>, done: string) => {
    setBusy(true)
    try {
      await action()
      success(done)
      await refresh()
    } catch (e) {
      showError((e as Error).message)
      await refresh()
    } finally {
      setBusy(false)
    }
  }
  const send = () => run(async () => { await replyToIssue(issue.id, message); setMessage('') }, 'Reply sent.')
  const change = (status: Exclude<IssueStatus, 'duplicate'>, progress?: IssueProgress) => run(async () => {
    await setIssueStatus(issue, status, progress)
    if (status === 'open') setCloseReason(null)
  }, ACTION_DONE[status])
  const flip = issue.visibility === 'public' ? 'private' : 'public'
  const toggleConversationLock = () => run(
    () => setIssueConversationLock(issue, !issue.conversation_locked),
    issue.conversation_locked ? 'Conversation unlocked.' : 'Conversation locked.',
  )
  const changeVisibility = () => run(() => setIssueVisibility(issue, flip), flip === 'private' ? 'Only you and administrators can see it now.' : 'Anyone who can view issues can read it now.')
  const remove = async () => {
    setBusy(true)
    try {
      await deleteIssue(issue)
      setDeleting(false)
      success('Issue deleted.')
      await router.navigate({ to: appPaths.issues, replace: true })
      await refresh()
    } catch (e) {
      showError((e as Error).message)
      await refresh()
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mx-auto max-w-3xl space-y-6 lg:max-w-5xl">
      <IssueHeader issue={issue} reporterAvatar={participants[0]?.avatar_url} menu={canEditIssue(issue, isAdministrator) ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" disabled={busy} aria-label="More issue actions"><FontAwesomeIcon icon={faEllipsis} /></Button></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => setEditingDetails(true)}><FontAwesomeIcon icon={faPen} />Edit issue</DropdownMenuItem>
            {canChangeVisibility(issue, isAdministrator) ? <DropdownMenuItem onSelect={() => void changeVisibility()}>
              {flip === 'private' ? 'Make private' : 'Make public'}
            </DropdownMenuItem> : null}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null} />
      {editingDetails && canEditIssue(issue, isAdministrator) ? (
        <EditIssueDialog key={issue.id} issue={issue} onClose={() => setEditingDetails(false)} onSaved={() => {
          setEditingDetails(false)
          success('Issue updated.')
          void refresh().catch((e: Error) => showError(e.message))
        }} />
      ) : null}
      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_14rem] lg:gap-8">
        <div className="min-w-0 space-y-6">
          {opening ? <IssueMessage post={opening} issue={issue} opening /> : null}
          <IssueMentionedIn key={issue.id} posts={replies} />
          {replies.length ? <section className="space-y-3" aria-label="Comments">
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
          </section> : null}
          {issue.conversation_locked ? <p className="text-center text-sm text-muted-foreground">
            <FontAwesomeIcon icon={faLock} className="mr-2" />Conversation locked. Only administrators can reply.
          </p> : null}
          {issue.can_post || actions.length > 0 ? <div className="space-y-3">
            {issue.can_post ? <Card>
              <CardContent className="space-y-3">
                <IssueReplyInput key={issue.id} issueID={issue.id} value={message} disabled={busy} onChange={setMessage}
                  placeholder={isAdministrator ? 'Reply to the reporter' : issue.mine ? 'Add more detail or reply to an administrator' : 'Say what you see, or reply to an administrator'} />
              </CardContent>
            </Card> : null}
            <CardActions className="flex-row flex-wrap justify-end">
              {!isAdministrator && actions.includes('fixed') ? (
                <Button variant="outline" disabled={busy} onClick={() => void change('fixed')}>
                  <FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.fixed} className="text-purple-500" />
                  Close issue
                </Button>
              ) : !isAdministrator && actions.includes('open') ? (
                <Button variant="outline" disabled={busy} onClick={() => void change('open')}>
                  <FontAwesomeIcon icon={faRotate} className="text-status-success" />
                  Reopen issue
                </Button>
              ) : actions.includes('fixed') ? <div className="flex">
                <Button variant="outline" className="rounded-r-none" disabled={busy} onClick={() => closeReason === 'duplicate' && canCloseAsDuplicate(issue, isAdministrator) ? setDuplicating(true) : void change(closeReason === 'not_planned' && actions.includes('not_planned') ? 'not_planned' : 'fixed')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS[closeReason ?? 'fixed']} className={closeReason === null || closeReason === 'fixed' ? 'text-purple-500' : 'text-muted-foreground'} />{issueCloseLabel(closeReason)}</Button>
                {actions.includes('not_planned') || canCloseAsDuplicate(issue, isAdministrator) ? <DropdownMenu>
                  <DropdownMenuTrigger asChild><Button variant="outline" size="icon" className="rounded-l-none border-l-0" disabled={busy} aria-label="Choose closure reason"><FontAwesomeIcon icon={faChevronDown} /></Button></DropdownMenuTrigger>
                  <DropdownMenuContent align="end" side="top">
                    {isAdministrator ? <>{(Object.keys(ISSUE_PROGRESS) as IssueProgress[]).map(progress => <DropdownMenuItem key={progress} className={issue.progress === progress ? "data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" : undefined} disabled={busy || issue.progress === progress} onSelect={() => void run(() => setIssueProgress(issue, progress), `Issue marked ${ISSUE_PROGRESS[progress]}.`)}><FontAwesomeIcon icon={ISSUE_PROGRESS_ICONS[progress]} className="text-status-success" />{ISSUE_PROGRESS[progress]}</DropdownMenuItem>)}<DropdownMenuSeparator /></> : null}
                    <DropdownMenuLabel>Close issue as</DropdownMenuLabel>
                    <DropdownMenuItem onSelect={() => setCloseReason('fixed')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.fixed} className="text-purple-500" />Done{(closeReason === null || closeReason === 'fixed') ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem>
                    {actions.includes('not_planned') ? <DropdownMenuItem onSelect={() => setCloseReason('not_planned')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.not_planned} className="text-muted-foreground" />Not planned{closeReason === 'not_planned' ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem> : null}
                    {canCloseAsDuplicate(issue, isAdministrator) ? <DropdownMenuItem onSelect={() => setCloseReason('duplicate')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.duplicate} className="text-muted-foreground" />Duplicate{closeReason === 'duplicate' ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem> : null}
                  </DropdownMenuContent>
                </DropdownMenu> : null}
              </div> : actions.includes('open') ? <div className="flex">
                <Button variant="outline" className="rounded-r-none" disabled={busy} onClick={() => void change('open', reopenProgress)}><FontAwesomeIcon icon={faRotate} className="text-status-success" />{reopenProgress === 'backlog' ? 'Reopen issue' : `Reopen as ${ISSUE_PROGRESS[reopenProgress]}`}</Button>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild><Button variant="outline" size="icon" className="rounded-l-none border-l-0" disabled={busy} aria-label="Choose reopen status"><FontAwesomeIcon icon={faChevronDown} /></Button></DropdownMenuTrigger>
                  <DropdownMenuContent align="end" side="top"><DropdownMenuLabel>Reopen issue as</DropdownMenuLabel>
                    {(Object.keys(ISSUE_PROGRESS) as IssueProgress[]).map(progress => <DropdownMenuItem key={progress} onSelect={() => setReopenProgress(progress)}><FontAwesomeIcon icon={ISSUE_PROGRESS_ICONS[progress]} className="text-status-success" />{ISSUE_PROGRESS[progress]}{reopenProgress === progress ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem>)}
                    {isAdministrator ? <><DropdownMenuSeparator />
                      <DropdownMenuItem className="data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" disabled={busy || issue.status === 'fixed'} onSelect={() => void change('fixed')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.fixed} className="text-purple-500" />Done</DropdownMenuItem>
                      <DropdownMenuItem className="data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" disabled={busy || issue.status === 'not_planned'} onSelect={() => void change('not_planned')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.not_planned} className="text-muted-foreground" />Not planned</DropdownMenuItem>
                      <DropdownMenuItem className="data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" disabled={busy || issue.status === 'duplicate'} onSelect={() => setDuplicating(true)}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.duplicate} className="text-muted-foreground" />Duplicate</DropdownMenuItem>
                    </> : null}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div> : null}
              {issue.can_post ? <Button disabled={busy || message.trim() === ''} onClick={() => void send()}>{busy ? <Spinner className="size-4" /> : null}Send reply</Button> : null}
            </CardActions>
          </div> : null}
          {!issue.can_post && !issue.conversation_locked ? <p className="text-center text-sm text-muted-foreground">
            Only the reporter, people who have this too and administrators can reply to this issue.{issue.can_follow ? ' Say “Me too” to join in.' : ''}
          </p> : null}
        </div>
        <IssueSidebar issue={issue} participants={participants} followerNames={followerNames} anonymousFollowers={anonymousFollowers}
          actions={isAdministrator ? {
            disabled: busy,
            toggleConversationLock: () => void toggleConversationLock(),
            deleteIssue: () => setDeleting(true),
          } : undefined} />
      </div>
      <DuplicateDialog issue={issue} open={duplicating} onOpenChange={setDuplicating} onDone={refresh} />
      <ResponsiveDialog icon={faTrash} tone="destructive" open={deleting} onOpenChange={setDeleting} title={`Delete issue #${issue.id}?`}
        description="This permanently deletes the issue, its comments, and associated notifications. This cannot be undone."
        footer={<><Button variant="outline" disabled={busy} onClick={() => setDeleting(false)}>Cancel</Button><Button variant="destructive" disabled={busy} onClick={() => void remove()}>{busy ? <Spinner className="size-4" /> : null}Delete issue</Button></>}><p>Duplicate issues will remain, but their links to this issue will be removed.</p></ResponsiveDialog>
    </div>
  )
}

export default IssuePage
