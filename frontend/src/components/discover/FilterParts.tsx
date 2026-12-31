import type { ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faXmark } from '@fortawesome/free-solid-svg-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'

/** One filter, under its name. */
export const FilterSection = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className="space-y-2">
    <h3 className="text-sm font-semibold">{title}</h3>
    {children}
  </section>
)

/** A picked choice with a button to take it off. */
export const FilterChip = ({ label, onRemove }: { label: string; onRemove: () => void }) => (
  <Badge variant="secondary" className="gap-1 pr-1">
    {label}
    <button type="button" aria-label={`Remove ${label}`} className="rounded-sm p-0.5 hover:bg-muted" onClick={onRemove}>
      <FontAwesomeIcon icon={faXmark} className="size-3" />
    </button>
  </Badge>
)

/** A choice that is on or off, as a badge. */
export const FilterToggle = ({ on, onClick, children }: { on: boolean; onClick: () => void; children: ReactNode }) => (
  <Button type="button" size="sm" variant={on ? 'default' : 'outline'} className="rounded-full" aria-pressed={on} onClick={onClick}>{children}</Button>
)

/** Checkboxes for a list of choices. */
export const FilterCheckList = <ID extends number | string>({ options, chosen, onChange, idPrefix }: { options: readonly { id: ID; name: string }[]; chosen: readonly ID[]; onChange: (ids: ID[]) => void; idPrefix: string }) => (
  <div className="grid grid-cols-2 gap-x-3 gap-y-2">
    {options.map((o, i) => (
      <div key={o.id} className="flex items-center gap-2">
        <Checkbox id={`${idPrefix}-${i}`} checked={chosen.includes(o.id)}
          onCheckedChange={(on) => onChange(on ? [...chosen, o.id] : chosen.filter((c) => c !== o.id))} />
        <Label htmlFor={`${idPrefix}-${i}`} className="cursor-pointer text-sm font-normal">{o.name}</Label>
      </div>
    ))}
  </div>
)
