import { useState } from 'react'
import { Link, useParams, useRouter } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../contexts/AlertContext'
import { useAuth } from '../contexts/AuthContext'
import { useAccountDisplay } from '../hooks/useAccountDisplay'
import { useIssueThread, useRefreshIssues } from '../hooks/useIssues'
import { ISSUE_MESSAGE_MAX, postLine, replyToIssue, setIssueStatus, statusActions, type Issue, type IssuePost, type IssueStatus } from '../lib/issues'
import { IssueStatusPill, IssueSubject } from '../components/discover/IssueCard'
import { CardActions } from '../components/common/CardActions'
import { Poster } from '../components/library/LibraryOverview'
import { appLinks } from '../router/appLinks'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'

const ACTION_LABELS: Record<IssueStatus, string> = { open: 'Reopen', fixed: 'Mark fixed', wont_fix: 'Won’t fix' }

const Back = () => {
  const router = useRouter()
  return <Button variant="ghost" size="sm" onClick={() => router.history.back()}><FontAwesomeIcon icon={faArrowLeft} />Back</Button>
}

/** A message in the thread, or a line saying who changed the status. */
const Post = ({ post }: { post: IssuePost }) => {
  const { formatRelative } = useAccountDisplay()
  if (post.kind !== 'message') {
    return <li className="text-center text-xs text-muted-foreground">{postLine(post)} · {formatRelative(post.created_at)}</li>
  }
  return (
    <li className={cn('max-w-[85%] space-y-1 rounded-xl border p-3 shadow-sm', post.mine ? 'ml-auto bg-primary/10' : 'bg-surface')}>
      <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        <span className="font-semibold text-foreground">{post.mine ? 'You' : post.author ?? 'Someone'}</span>
        {post.staff ? <span className="rounded-full bg-primary px-2 py-0.5 font-semibold text-primary-foreground">Admin</span> : null}
        <span>{formatRelative(post.created_at)}</span>
      </div>
      <p className="text-sm whitespace-pre-wrap wrap-break-word">{post.body}</p>
    </li>
  )
}

const IssueHeader = ({ issue }: { issue: Issue }) => {
  const { formatRelative } = useAccountDisplay()
  const link = appLinks.discoverTitle(issue)
  return (
    <div className="flex items-center gap-4 rounded-xl border bg-surface p-4 shadow-sm">
      <Link {...link} className="shrink-0"><Poster url={issue.poster_url} title={issue.title} className="aspect-2/3 w-16 shadow-sm sm:w-20" /></Link>
      <div className="min-w-0 space-y-1.5">
        <Link {...link} className="block truncate text-xl font-bold underline-offset-4 hover:underline" title={issue.title}>{issue.title}{issue.year ? <span className="ml-2 font-normal text-muted-foreground">({issue.year})</span> : null}<span className="ml-2 text-base font-normal text-muted-foreground">#{issue.id}</span></Link>
        <div className="text-sm text-muted-foreground"><IssueSubject issue={issue} /></div>
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <IssueStatusPill status={issue.status} />
          <span className="text-muted-foreground">Reported {formatRelative(issue.created_at)}{issue.mine ? '' : ` by ${issue.reporter}`}</span>
        </div>
      </div>
    </div>
  )
}

/** One issue report and its thread: replies from the reporter and administrators, and status changes. */
export const IssuePage = () => {
  const { issueId } = useParams({ strict: false }) as { issueId?: string }
  const id = Number(issueId)
  const valid = Number.isSafeInteger(id) && id > 0
  const { data, error, isLoading } = useIssueThread(valid ? id : null)
  const { isAdministrator } = useAuth()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  if (!valid) return <div className="space-y-4"><Back /><p className="text-sm text-muted-foreground">There is no such issue.</p></div>
  if (isLoading && !data) return <div className="space-y-4"><Back /><Skeleton className="h-28 w-full rounded-xl" /><Skeleton className="h-40 w-full rounded-xl" /></div>
  if (error || !data) {
    return (
      <div className="space-y-4">
        <Back />
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>This issue can’t be shown</AlertTitle>
          <AlertDescription>{error ? (error as Error).message : 'No details.'}</AlertDescription>
        </Alert>
      </div>
    )
  }

  const { issue, posts } = data
  const actions = statusActions(issue, isAdministrator)
  const reopens = !isAdministrator && issue.status !== 'open'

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
  const change = (status: IssueStatus) => run(() => setIssueStatus(issue, status), status === 'open' ? 'Issue reopened.' : status === 'fixed' ? 'Marked fixed.' : 'Marked won’t fix.')

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <Back />
      <IssueHeader issue={issue} />
      <ul className="space-y-3">{posts.map((p) => <Post key={p.id} post={p} />)}</ul>
      <Card>
        <CardContent className="space-y-3">
          <Textarea aria-label="Reply" rows={3} maxLength={ISSUE_MESSAGE_MAX} value={message} disabled={busy} onChange={(e) => setMessage(e.target.value)}
            placeholder={isAdministrator ? 'Reply to the reporter' : 'Add more detail or reply to an administrator'} />
          {reopens ? <p className="text-xs text-muted-foreground">Replying reopens this issue.</p> : null}
          <CardActions>
            {actions.map((status) => (
              <Button key={status} variant="outline" disabled={busy} onClick={() => void change(status)}>{ACTION_LABELS[status]}</Button>
            ))}
            <Button disabled={busy || message.trim() === ''} onClick={() => void send()}>{busy ? <Spinner className="size-4" /> : null}Send reply</Button>
          </CardActions>
        </CardContent>
      </Card>
    </div>
  )
}

export default IssuePage
