import { useState } from 'react'
import { useParams, useRouter } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faEllipsis, faLock, faPen, faTrash } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../contexts/AlertContext'
import { useAuth } from '../contexts/AuthContext'
import { useIssueThread, useRefreshIssues } from '../hooks/useIssues'
import {
  ISSUE_PROGRESS, setIssueProgress, deleteIssue, replyToIssue, setIssueStatus, setIssueVisibility, setIssueConversationLock, type IssueStatus, type IssueProgress,
} from '../lib/issues'
import { EditIssueDialog } from '../components/issues/EditIssueDialog'
import { IssueSidebar } from '../components/issues/IssueSidebar'
import { IssueMentionedIn } from '../components/issues/IssueMentionedIn'
import { IssueReplyInput } from '../components/issues/IssueReplyInput'
import { CardActions } from '../components/common/CardActions'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { IssueComments, IssueMessage } from '../components/issues/IssueTimeline'
import { IssueHeader } from '../components/issues/IssueHeader'
import { DuplicateDialog } from '../components/issues/DuplicateDialog'
import { IssueStatusButtons } from '../components/issues/IssueStatusButtons'

const ACTION_DONE: Record<Exclude<IssueStatus, 'duplicate'>, string> = { open: 'Issue reopened.', fixed: 'Closed as completed.', not_planned: 'Closed as not planned.' }

export const IssuePage = () => {
  const router = useRouter()
  const { issueId } = useParams({ strict: false }) as { issueId?: string }
  const id = Number(issueId)
  const valid = Number.isSafeInteger(id) && id > 0
  const { data, error, isLoading } = useIssueThread(valid ? id : null)
  const isModerator = useAuth().hasPermission('manage_issues')
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [duplicating, setDuplicating] = useState(false)
  const [editingDetails, setEditingDetails] = useState(false)
  const [deleting, setDeleting] = useState(false)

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

  const { issue, posts, participants, follower_names: followerNames, anonymous_followers: anonymousFollowers } = data
  const { can } = issue
  const opening = posts[0]?.kind === 'message' ? posts[0] : null
  const replies = opening ? posts.slice(1) : posts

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
  const change = (status: Exclude<IssueStatus, 'duplicate'>, progress?: IssueProgress) => run(() => setIssueStatus(issue, status, progress), ACTION_DONE[status])
  const flip = issue.visibility === 'public' ? 'private' : 'public'
  const toggleConversationLock = () => run(
    () => setIssueConversationLock(issue, !issue.conversation_locked),
    issue.conversation_locked ? 'Conversation unlocked.' : 'Conversation locked.',
  )
  const changeVisibility = () => run(() => setIssueVisibility(issue, flip), flip === 'private' ? 'Only you and people who manage issues can see it now.' : 'Anyone who can view issues can read it now.')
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
      <IssueHeader issue={issue} menu={can.edit ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" disabled={busy} aria-label="More issue actions"><FontAwesomeIcon icon={faEllipsis} /></Button></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => setEditingDetails(true)}><FontAwesomeIcon icon={faPen} />Edit issue</DropdownMenuItem>
            {can.change_visibility ? <DropdownMenuItem onSelect={() => void changeVisibility()}>
              {flip === 'private' ? 'Make private' : 'Make public'}
            </DropdownMenuItem> : null}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null} />
      {editingDetails && can.edit ? (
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
          <IssueComments issue={issue} replies={replies} />
          {issue.conversation_locked ? <p className="text-center text-sm text-muted-foreground">
            <FontAwesomeIcon icon={faLock} className="mr-2" />Conversation locked. Only people who manage issues can reply.
          </p> : null}
          {issue.can_post || can.statuses.length > 0 ? <div className="space-y-3">
            {issue.can_post ? <Card>
              <CardContent className="space-y-3">
                <IssueReplyInput key={issue.id} issueID={issue.id} value={message} disabled={busy} onChange={setMessage}
                  placeholder={isModerator ? 'Reply to the reporter' : issue.mine ? 'Add more detail or reply' : 'Say what you see, or reply'} />
              </CardContent>
            </Card> : null}
            <CardActions className="flex-row flex-wrap justify-end">
              <IssueStatusButtons key={issue.status} issue={issue} busy={busy} onChange={change} onDuplicate={() => setDuplicating(true)}
                onProgress={progress => run(() => setIssueProgress(issue, progress), `Issue marked ${ISSUE_PROGRESS[progress]}.`)} />
              {issue.can_post ? <Button disabled={busy || message.trim() === ''} onClick={() => void send()}>{busy ? <Spinner className="size-4" /> : null}Send reply</Button> : null}
            </CardActions>
          </div> : null}
          {!issue.can_post && !issue.conversation_locked ? <p className="text-center text-sm text-muted-foreground">
            Only the reporter, people who have this too and people who manage issues can reply to this issue.{issue.can_follow ? ' Say “Me too” to join in.' : ''}
          </p> : null}
        </div>
        <IssueSidebar issue={issue} participants={participants} followerNames={followerNames} anonymousFollowers={anonymousFollowers}
          actions={can.lock || can.delete ? {
            disabled: busy,
            toggleConversationLock: can.lock ? () => void toggleConversationLock() : undefined,
            deleteIssue: can.delete ? () => setDeleting(true) : undefined,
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
