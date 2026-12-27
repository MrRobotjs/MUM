import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PROFILE_NAME_MAX } from '../../lib/profiles'

export const ProfileNameField = ({ value, required, disabled, onChange }: { value: string; required: boolean; disabled: boolean; onChange: (name: string) => void }) => (
  <div className="max-w-xl space-y-2">
    <Label htmlFor="profile-name">Profile name</Label>
    <Input id="profile-name" autoComplete="off" maxLength={PROFILE_NAME_MAX} required={required} disabled={disabled} value={value} aria-describedby="profile-name-hint" onChange={(event) => onChange(event.target.value)} />
    <p id="profile-name-hint" className="text-xs text-muted-foreground">People see this name. You still sign in with your username.</p>
  </div>
)
