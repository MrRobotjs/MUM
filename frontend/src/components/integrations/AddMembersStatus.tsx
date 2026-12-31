import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faPlus, faRotateRight } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { useDiscordAddMembers } from '../../hooks/useSettings'
import { addMembersStatus } from '../../lib/discordSignIn'
import { appPaths } from '../../router/appLinks'
import { useAuth } from '../../contexts/AuthContext'

/** Whether MUM's bot can add people to the saved Discord server, and what to do when it can't. */
export function AddMembersStatus() {
  const { hasPermission } = useAuth()
  const { status, error, checking, check } = useDiscordAddMembers(true)
  if (error) {
    return (
      <div className="flex flex-wrap items-center gap-3">
        <p role="status" className="min-w-0 flex-1 basis-56 text-xs text-status-warning">{(error as Error).message}</p>
        <Button type="button" variant="outline" size="sm" disabled={checking} onClick={() => void check()}><FontAwesomeIcon icon={faRotateRight} />Check again</Button>
      </div>
    )
  }
  if (!status) return <p role="status" className="text-xs text-muted-foreground">Checking the bot…</p>
  const { text, action } = addMembersStatus(status)
  return (
    <div className="flex flex-wrap items-center gap-3">
      <p role="status" className={`min-w-0 flex-1 basis-56 text-xs ${status.problem ? 'text-status-warning' : 'text-status-success'}`}>
        {status.problem ? null : <FontAwesomeIcon icon={faCircleCheck} className="mr-1.5" />}{text}
        {status.problem ? ' Until then, people join with your invite link.' : null}
      </p>
      {action === 'set_up' && hasPermission('discord_bot') ? <Button asChild variant="outline" size="sm"><Link to={appPaths.discordBot}>Set up the bot</Link></Button> : null}
      {(action === 'add' || action === 'give_access') && status.invite_url ? (
        <Button asChild variant="outline" size="sm"><a href={status.invite_url} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faPlus} />{action === 'add' ? 'Add to Discord' : 'Give access'}</a></Button>
      ) : null}
    </div>
  )
}
