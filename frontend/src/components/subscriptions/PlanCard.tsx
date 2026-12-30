import { type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck } from '@fortawesome/free-solid-svg-icons'
import { ServiceIcon } from '@/components'
import { Card } from '@/components/ui/card'
import { getServiceChipClass } from '../../config/mediaServiceMetadata'
import { formatPrice, formatRate, planHighlights, planTerm, priceEvery, type PlanServerInfo, type PlanValues } from '../../lib/plans'
import { serverColorStyle } from '../../lib/serverColor'
import { cn } from '@/lib/utils'

/** A plan as members see it: its price, its servers and what it gives. tag sits beside the name and children at the bottom. */
export function PlanCard({ plan, servers, tag, className, serverRows, children }: { plan: PlanValues; servers: readonly PlanServerInfo[]; tag?: ReactNode; serverRows?: ReactNode; className?: string; children?: ReactNode }) {
  const highlights = planHighlights(plan, servers, !serverRows)
  const yearly = plan.price?.every === 'month' ? priceEvery(plan, 'year') : null
  return (
    <Card className={cn('flex h-full flex-col gap-4 p-5', className)}>
      <div className="flex items-start justify-between gap-3">
        <h3 className="min-w-0 text-lg font-semibold wrap-break-word">{plan.name || 'Untitled plan'}</h3>
        {tag}
      </div>
      <p className="flex flex-wrap items-baseline gap-x-2">
        <span className="text-3xl font-semibold">{!plan.price ? 'Free' : plan.price.amount ? formatPrice(plan.price) : '–'}</span>
        <span className="text-sm text-muted-foreground">{planTerm(plan)}{yearly ? ` or ${formatRate(yearly)}` : ''}</span>
      </p>
      {plan.description ? <p className="text-sm whitespace-pre-line text-muted-foreground wrap-break-word">{plan.description}</p> : null}
      {!serverRows && plan.servers.length ? (
        <ul className="flex flex-wrap gap-2">
          {plan.servers.map((given) => {
            const server = servers.find((s) => s.id === given.server_id)
            return server ? (
              <li key={given.server_id} style={serverColorStyle(server.service_type, server.color)}
                className={cn('inline-flex max-w-full items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium', getServiceChipClass(server.service_type))}>
                <ServiceIcon serviceType={server.service_type} className="size-3.5 shrink-0" />
                <span className="truncate">{server.server_nickname}</span>
              </li>
            ) : null
          })}
        </ul>
      ) : null}
      {highlights.length > 0 && <ul className="space-y-2 text-sm">
        {highlights.map((line) => (
          <li key={line} className="flex items-start gap-2">
            <FontAwesomeIcon icon={faCheck} className="mt-1 size-3 shrink-0 text-primary" />
            <span className="min-w-0 wrap-break-word">{line}</span>
          </li>
        ))}
      </ul>}
      {serverRows}
      {children ? <div className="mt-auto pt-1">{children}</div> : null}
    </Card>
  )
}
