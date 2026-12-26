import { Button } from '@/components/ui/button'

/** One of a few choices, as buttons beside each other. */
export const Choice = <T extends string>({ label, value, options, onChange }: { label: string; value: T; options: readonly (readonly [T, string])[]; onChange: (value: T) => void }) => (
  <div role="group" aria-label={label} className="space-y-2">
    <p className="text-sm leading-none font-medium">{label}</p>
    <div className="flex gap-2">
      {options.map(([id, text]) => <Button key={id} type="button" variant={value === id ? 'default' : 'outline'} aria-pressed={value === id} onClick={() => onChange(id)}>{text}</Button>)}
    </div>
  </div>
)
