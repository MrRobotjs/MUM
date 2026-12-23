import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCode, faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Badge } from '../common/Badge'
import { parameterGroups, type NotificationParameter, type NotificationTrigger } from '../../lib/destinations'

type ListProps = { parameters: NotificationParameter[]; trigger: NotificationTrigger; onPick: (name: string) => void }

/** A trigger's parameters by category, with a search. Clicking one picks it. */
export function ParameterList({ parameters, trigger, onPick }: ListProps) {
  const [search, setSearch] = useState('')
  const groups = parameterGroups(parameters, trigger, search)
  return (
    <div className="space-y-5 px-1">
      <div className="sticky top-0 z-10 -mx-1 bg-surface p-1">
        <div className="relative">
          <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input autoFocus value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search by name or description" aria-label="Search parameters" className="pl-9" maxLength={100} />
        </div>
      </div>
      {groups.length === 0 ? <p className="text-sm text-muted-foreground">No parameters match your search.</p> : groups.map(({ group, parameters: list }) => (
        <section key={group} className="space-y-2">
          <h4 className="text-sm font-medium">{group}</h4>
          <ul className="divide-y divide-border overflow-hidden rounded-lg border border-border">
            {list.map((p) => (
              <li key={p.name}>
                <button type="button" onClick={() => onPick(p.name)} className="grid w-full gap-x-4 gap-y-1 px-4 py-2.5 text-left text-sm transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:outline-none sm:grid-cols-[10rem_1fr]">
                  <span className="font-mono"><Badge color="bg-primary" variant="fill" hover={false}>{`{${p.name}}`}</Badge></span>
                  <span>{p.description}{p.note ? <span className="text-muted-foreground"> ({p.note})</span> : null}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}

export function ParametersDialog({ open, onOpenChange, onCloseAutoFocus, ...list }: ListProps & { open: boolean; onOpenChange: (open: boolean) => void; onCloseAutoFocus: (event: Event) => void }) {
  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} onCloseAutoFocus={onCloseAutoFocus} size="md" icon={faCode} title={`${list.trigger.label} parameters`}
      description="Click one to add it where your cursor was. One with no value shows as blank."
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>Close</Button>}>
      <ParameterList {...list} />
    </ResponsiveDialog>
  )
}
