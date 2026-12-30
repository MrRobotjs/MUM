import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronDown, faCircleExclamation, faTriangleExclamation, faUsers } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'
import { MemberStatusBadge } from '../discover/StatusBadges'
import { AvatarName } from '../users/AccountAvatar'
import { useAuth } from '../../contexts/AuthContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { usePlanMembers } from '../../hooks/usePlanMembers'
import { awaitingAcceptance, memberNeeds, thenPlan, untilLabel, type PlanMember } from '../../lib/planMembers'
import { appLinks } from '../../router/appLinks'
import { MemberAccess } from './MemberAccess'
import { HeldEndings } from './HeldEndings'
import { MemberMenu } from './MemberActions'

function MemberRow({ member, refresh }: { member: PlanMember; refresh: () => Promise<unknown> }) {
  const { formatTimestamp } = useAccountDisplay()
  const [open, setOpen] = useState(false)
  const { hasPermission } = useAuth()
  const name = <AvatarName url={null} name={member.name} />
  const showAccess = memberNeeds(member).length > 0 || member.servers.some(server => awaitingAcceptance(member, server))
  const shown = open || showAccess || member.working || member.held
  const until = member.access_ends_at === null ? 'Never ends' : `${untilLabel(member)} ${formatTimestamp(member.access_ends_at, 'date')}`
  const then = thenPlan(member)
  return (
    <li className="px-4 py-3">
      <div className="flex items-center gap-3">
        <div className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_6rem_minmax(0,1fr)]">
          {hasPermission('view_users') ? <Link {...appLinks.user(member.user_uuid)} className="max-w-full justify-self-start font-medium hover:underline">{name}</Link> : <span className="max-w-full justify-self-start font-medium">{name}</span>}
          <span className="hidden truncate text-sm md:block">{member.plan_name}</span>
          <span className="justify-self-end md:justify-self-start"><MemberStatusBadge status={member.status} /></span>
          <span className="col-span-2 text-sm wrap-break-word text-muted-foreground md:col-span-1"><span className="md:hidden">{member.plan_name} · </span>{until}{then ? `, then ${then}` : ''}</span>
        </div>
        <div className="flex shrink-0 items-center">
          {member.working ? <span className="flex size-9 items-center justify-center"><Spinner className="size-4" /></span> : showAccess || member.held ? <span className="hidden size-9 md:block" /> : (
            <Button variant="ghost" size="icon" aria-expanded={open} aria-label={`${member.name}’s servers`} onClick={() => setOpen(!open)}>
              <FontAwesomeIcon icon={faChevronDown} className={cn('transition-transform', open && 'rotate-180')} />
            </Button>
          )}
          {member.can_change ? <MemberMenu member={member} refresh={refresh} /> : hasPermission('manage_members') ? <span className="size-9" /> : null}
        </div>
      </div>
      {shown ? <div className="mt-3 border-t pt-3"><MemberAccess member={member} /></div> : null}
    </li>
  )
}

/** Everyone on a plan, those who need a decision or attention first. */
export function MembersList() {
  const { data, error, mutate } = usePlanMembers()
  if (error) {
    return (
      <Alert variant="destructive">
        <FontAwesomeIcon icon={faCircleExclamation} />
        <AlertTitle>Failed to load the members</AlertTitle>
        <AlertDescription>{(error as Error).message}</AlertDescription>
      </Alert>
    )
  }
  if (!data) return <Skeleton className="h-64 w-full rounded-xl" />
  if (!data.length) {
    return (
      <Empty className="border border-dashed border-border/60 bg-muted/30 py-10 sm:py-12">
        <EmptyHeader>
          <EmptyMedia variant="icon"><FontAwesomeIcon icon={faUsers} /></EmptyMedia>
          <EmptyTitle>No members yet</EmptyTitle>
          <EmptyDescription>Add someone to a plan to give them its servers, libraries and requests.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }
  const held = data.filter((m) => m.held)
  const attention = data.filter((m) => !m.held && memberNeeds(m).length > 0)
  const rest = data.filter((m) => !m.held && !attention.includes(m))
  return (
    <div className="space-y-4">
      {held.length ? <HeldEndings members={held} refresh={() => mutate()} /> : null}
      {attention.length ? (
        <Alert variant="warning">
          <FontAwesomeIcon icon={faTriangleExclamation} />
          <AlertTitle>{attention.length === 1 ? '1 member needs attention' : `${attention.length} members need attention`}</AlertTitle>
          <AlertDescription>{attention.length === 1 ? 'The reason is under their name.' : 'The reason is under each name.'}</AlertDescription>
        </Alert>
      ) : null}
      <ul className="divide-y rounded-xl border bg-card">{[...held, ...attention, ...rest].map((m) => <MemberRow key={m.id} member={m} refresh={() => mutate()} />)}</ul>
    </div>
  )
}
