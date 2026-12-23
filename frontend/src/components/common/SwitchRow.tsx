import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'

/** A labelled switch with a hint under the label and the switch on the right. */
export const SwitchRow = ({ id, label, hint, checked, onChange, disabled }: { id: string; label: string; hint: string; checked: boolean; onChange: (on: boolean) => void; disabled?: boolean }) => (
  <div className="flex items-start justify-between gap-4">
    <div>
      <Label htmlFor={id}>{label}</Label>
      <p className="text-xs text-muted-foreground">{hint}</p>
    </div>
    <Switch id={id} checked={checked} onCheckedChange={(on) => onChange(on === true)} disabled={disabled} />
  </div>
)
