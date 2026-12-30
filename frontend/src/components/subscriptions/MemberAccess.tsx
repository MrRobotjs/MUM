import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faStripeS } from '@fortawesome/free-brands-svg-icons'
import { Badge } from '../common/Badge'
import { faClock, faCheck, faMinus, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { Spinner } from '@/components/ui/spinner'
import { awaitingAcceptance, givenText, memberNeeds, serverText, type PlanMember } from '../../lib/planMembers'

/** How giving or taking the plan's access went, one line per server. */
export function MemberAccess({ member }: { member: PlanMember }) {
  const needs = new Map(memberNeeds(member).map((n) => [n.server.server_id, n.text]))
  return (
    <ul className="space-y-2 text-sm">
      {member.servers.map((server) => {
        const problem = needs.get(server.server_id), added = givenText(server)
        const waiting = awaitingAcceptance(member, server)
        const going = member.working && (server.state === 'pending' || server.state === 'working')
        return (
          <li key={server.server_id} className="flex items-start gap-2">
            <span className="mt-0.5 flex size-4 shrink-0 items-center justify-center text-xs">
              {waiting ? <FontAwesomeIcon icon={faClock} className="text-status-warning" /> : problem ? <FontAwesomeIcon icon={faTriangleExclamation} className="text-amber-500" /> : going ? <Spinner className="size-3.5" /> : <FontAwesomeIcon icon={server.state === 'ended' ? faMinus : faCheck} className={server.state === 'ended' ? 'text-muted-foreground' : 'text-primary'} />}
            </span>
            <span className="min-w-0 wrap-break-word">
              <span className="inline-flex flex-wrap items-center gap-2">
                <span className="font-medium">{server.server_name}</span>
                {waiting && <Badge color="bg-amber-600" hover={false}>Awaiting acceptance</Badge>}
              </span>
              <span className="text-muted-foreground">{' · '}{problem ?? serverText(member, server)}</span>
              {(problem || waiting) && added && member.status !== 'ended' ? <span className="block text-xs text-muted-foreground">{added}</span> : null}
            </span>
          </li>
        )
      })}
      {member.by_stripe && member.stripe_url ? (
        <li className="flex items-start gap-2">
          <span className="mt-0.5 flex size-4 shrink-0 items-center justify-center text-xs"><FontAwesomeIcon icon={member.stripe_missing ? faTriangleExclamation : faStripeS} className={member.stripe_missing ? 'text-amber-500' : 'text-muted-foreground'} /></span>
          <span className="min-w-0 wrap-break-word">
            <a href={member.stripe_url} target="_blank" rel="noopener noreferrer" className="font-medium hover:underline">Pays with Stripe</a>
            {member.stripe_missing ? <span className="text-muted-foreground"> · Stripe doesn’t know this subscription, so they keep their access until you end the plan.</span> : null}
          </span>
        </li>
      ) : null}
    </ul>
  )
}
