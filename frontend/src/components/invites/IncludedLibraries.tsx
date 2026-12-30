import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBook, faChevronDown, faGamepad } from '@fortawesome/free-solid-svg-icons'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { ServiceIcon } from '../services/ServiceIcon'
import { getServiceChipClass } from '../../config/mediaServiceMetadata'
import { serverColorStyle } from '../../lib/serverColor'
import { serverLayout } from '../../lib/serverLibraryLayout'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { libraryTypeIcon } from '../../lib/libraryTypeIcon'
import { libraryUnit, type IncludedLibrary } from '../../lib/includedLibraries'
import type { InvitedPlan } from '../../lib/invitedPlans'

function Count({ count, service, type }: { count: number; service: string; type: string | null }) {
  return <span className="shrink-0 text-muted-foreground">
    <strong className="font-semibold text-foreground tabular-nums">{count.toLocaleString()}</strong>{' '}
    {libraryUnit(service, type)[count === 1 ? 0 : 1]}
  </span>
}

type ListProps = { libraries: IncludedLibrary[]; service: string }

function LibraryRows({ libraries, service }: ListProps) {
  return <ul>{libraries.map((l, index) => (
    <li key={index} className="flex items-center gap-3 border-t py-3 text-sm">
      <FontAwesomeIcon icon={libraryTypeIcon(l.library_type)} className="w-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 wrap-anywhere">{l.name}</span>
      {l.item_count !== null && <Count count={l.item_count} type={l.library_type} service={service} />}
    </li>
  ))}</ul>
}

function Expand({ open, toggle, label }: { open: boolean; toggle: () => void; label: string }) {
  return <button type="button" aria-expanded={open} onClick={toggle}
    className="flex w-full cursor-pointer items-center justify-center gap-2 py-3 text-sm font-medium text-primary hover:underline">
    {label}<FontAwesomeIcon icon={faChevronDown} className={open ? 'rotate-180' : ''} />
  </button>
}

export function IncludedLibraries({ libraries, service }: ListProps) {
  const [open, setOpen] = useState(false)
  if (!libraries.length) return null
  return <section className="mb-5 rounded-lg border bg-surface px-4">
    <h3 className="flex items-center gap-2 pt-4 pb-3 font-semibold">
      Included libraries <Badge variant="secondary">{libraries.length.toLocaleString()}</Badge>
    </h3>
    <LibraryRows libraries={open ? libraries : libraries.slice(0, 5)} service={service} />
    {libraries.length > 5 && <div className="border-t">
      <Expand open={open} toggle={() => setOpen(!open)} label={open ? 'Show fewer libraries' : `Show all ${libraries.length.toLocaleString()} libraries`} />
    </div>}
  </section>
}

export function PlanLibraries({ plan }: { plan: InvitedPlan }) {
  const [expanded, setExpanded] = useState<number | null>(null)
  return <div className="divide-y border-y">
    {plan.servers.map(server => {
      const { id, service_type: service, server_nickname: name } = server
      const libraries = plan.includedLibraries.filter(l => l.server_id === id)
      const unit = serverLayout(service).library[libraries.length === 1 ? 0 : 1]
      const open = expanded === id
      return <Collapsible key={id} open={open} onOpenChange={value => setExpanded(value ? id : null)}>
        <CollapsibleTrigger disabled={!libraries.length}
          className="flex w-full cursor-pointer items-center gap-2.5 py-3 text-left text-sm enabled:hover:text-primary disabled:cursor-default">
          <span style={serverColorStyle(service, server.color)}
            className={cn('flex size-7 shrink-0 items-center justify-center rounded-full border', getServiceChipClass(service))}>
            <ServiceIcon serviceType={service} className="size-4" />
          </span>
          <span className="min-w-0 flex-1 font-semibold wrap-anywhere">{name}</span>
          {libraries.length > 0 && <>
            <span className="text-xs text-muted-foreground">{libraries.length.toLocaleString()} {unit}</span>
            <FontAwesomeIcon icon={faChevronDown} className={cn('size-3 text-muted-foreground', open && 'rotate-180')} />
          </>}
        </CollapsibleTrigger>
        <CollapsibleContent>
          <ul className="divide-y pb-2 pl-3 sm:pl-10">
            {libraries.map((library, index) => (
              <li key={index} className="flex items-center gap-2.5 py-2 text-xs text-muted-foreground">
                <FontAwesomeIcon className="w-3.5 shrink-0" icon={service === 'romm' ? faGamepad : service === 'kavita' ? faBook : libraryTypeIcon(library.library_type)} />
                <span className="min-w-0 flex-1 wrap-anywhere">{library.name}</span>
                {library.item_count !== null && <span className="font-medium text-foreground tabular-nums">{library.item_count.toLocaleString()}</span>}
              </li>
            ))}
          </ul>
        </CollapsibleContent>
      </Collapsible>
    })}
  </div>
}
