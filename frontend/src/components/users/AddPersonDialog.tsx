import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faUserPlus } from '@fortawesome/free-solid-svg-icons'
import { requestJson } from '../../util/apiClient'
import { useAlerts } from '../../contexts'
import { useAuth } from '../../contexts/AuthContext'
import { useRoles } from '../../hooks/useRoles'
import { RoleBadge } from '../common/Badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'

/** Passwords are 12 to 1024 characters, the same rule the server applies. */
const passwordProblem = (password: string, confirm: string) => {
  if (password.length > 0 && password.length < 12) return 'Use at least 12 characters.'
  if (password.length > 1024) return 'Use at most 1024 characters.'
  if (confirm.length > 0 && confirm !== password) return "The passwords don't match."
  return null
}

/**
 * Adds a MUM account that signs in with a username and password, for someone
 * who isn't on any of your servers (a moderator, say). Roles are optional and
 * saved together with the account.
 */
export const AddPersonDialog = ({ open, onOpenChange, onAdded }: { open: boolean; onOpenChange: (open: boolean) => void; onAdded: () => void }) => {
  const { success, error: showError } = useAlerts()
  const { roles, catalog } = useRoles()
  const canAssign = useAuth().hasPermission('assign_roles')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [roleIds, setRoleIds] = useState<string[]>([])
  const [saving, setSaving] = useState(false)

  // Only roles the signed-in admin may hand out, highest first.
  const assignable = roles.filter((role) => role.member_assignment_available).sort((a, b) => b.position - a.position)
  const problem = passwordProblem(password, confirm)
  const ready = username.trim() !== '' && password.length >= 12 && confirm === password && !problem

  const reset = () => {
    setUsername('')
    setPassword('')
    setConfirm('')
    setRoleIds([])
  }
  const close = (next: boolean) => {
    if (saving) return
    if (!next) reset()
    onOpenChange(next)
  }
  const toggleRole = (id: string) => setRoleIds((current) => (current.includes(id) ? current.filter((v) => v !== id) : [...current, id]))

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!ready || saving) return
    setSaving(true)
    try {
      const chosen = roleIds.filter((id) => assignable.some((role) => role.id === id))
      await requestJson('/api/users', {
        method: 'POST',
        retryAuthentication: false,
        body: JSON.stringify(chosen.length > 0 ? { username: username.trim(), password, role_ids: chosen, snapshot_revision: catalog?.snapshot_revision } : { username: username.trim(), password }),
      })
      success(`Added ${username.trim()}.`)
      reset()
      onOpenChange(false)
      onAdded()
    } catch (err) {
      showError(`Couldn't add the person: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setSaving(false)
    }
  }

  return (
    <ResponsiveDialog icon={faUserPlus}
      size="sm"
      open={open}
      onOpenChange={close}
      title="Add Person"
      description="Create a MUM account for someone who isn't on any of your servers. They sign in with this username and password."
      footer={[
        <Button key="cancel" variant="outline" onClick={() => close(false)} disabled={saving}>
          Cancel
        </Button>,
        <Button key="submit" type="submit" form="add-person-form" disabled={!ready || saving}>
          {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faUserPlus} />}
          Add Person
        </Button>,
      ]}
    >
      <form id="add-person-form" onSubmit={submit} className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="add-person-username">Username</Label>
          <Input id="add-person-username" autoComplete="off" maxLength={255} value={username} onChange={(e) => setUsername(e.target.value)} required />
        </div>
        <div className="space-y-2">
          <Label htmlFor="add-person-password">Password</Label>
          <Input id="add-person-password" type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
        </div>
        <div className="space-y-2">
          <Label htmlFor="add-person-confirm">Confirm password</Label>
          <Input id="add-person-confirm" type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} aria-invalid={problem ? true : undefined} required />
          <p className={problem ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
            {problem ?? 'At least 12 characters. They can change it from their profile.'}
          </p>
        </div>
        {canAssign && assignable.length === 0 && (
          <p className="text-xs text-muted-foreground">No roles you can give yet. Create one on the Roles page to give them admin access.</p>
        )}
        {canAssign && assignable.length > 0 && (
          <div className="space-y-2">
            <Label>Roles (optional)</Label>
            <div className="space-y-1 rounded-lg border border-border p-2">
              {assignable.map((role) => (
                <Label key={role.id} className="flex cursor-pointer items-center gap-3 rounded-md p-2 font-normal hover:bg-accent">
                  <Checkbox checked={roleIds.includes(role.id)} onCheckedChange={() => toggleRole(role.id)} />
                  <RoleBadge role={role} kind="admin" />
                </Label>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">Only roles you can give are listed. A role with Administrator makes them an admin.</p>
          </div>
        )}
      </form>
    </ResponsiveDialog>
  )
}

export default AddPersonDialog
