import {getAccessToken} from '../../store/authStore'
import {changeAdminRole, valuesFromRole} from '../../lib/adminRoleChanges'
import {useAuth} from '../../contexts/AuthContext'
import { useState, useEffect, useRef } from 'react'
import { AdminRole, AdminPermission } from '../../hooks/useRoles'
import { useAlerts } from '../../contexts'
import { UnsavedChangesBar } from '@/components/common/UnsavedChangesBar'
import { RolePermissionFields } from './RolePermissionFields'
import { REQUEST_PERMISSION_IDS } from '@/lib/rolePermissions'

interface RolePermissionsTabProps {
  role: AdminRole
  permissions: AdminPermission[]
  onUpdate: () => Promise<void>
}

// The Request permissions a role holds, in the editor's order.
const savedRequests = (role: AdminRole) => REQUEST_PERMISSION_IDS.filter((id) => role.permissions.some((p) => p.id === id))

export const RolePermissionsTab = ({ role, permissions, onUpdate }: RolePermissionsTabProps) => {
  const { success, error: showError } = useAlerts()
  const {user,isOwner} = useAuth()
  const active = useRef(true)
  useEffect(() => {active.current=true;return()=>{active.current=false}}, [])
  const [baseRole,setBaseRole] = useState(role)
  const [submitting, setSubmitting] = useState(false)

  // Resolve only the current implemented permission, without name aliases.
  const adminPermission = permissions.find(
    (p) => p.implemented && p.name === 'administrator'
  )

  // Saved: whether the role holds Administrator now; the save bar shows while the switch differs.
  const savedAdministrator = (role.permissions || []).some((p) => (p.name || '').toLowerCase() === 'administrator')
  const [isAdministrator, setIsAdministrator] = useState<boolean>(savedAdministrator)
  const [requests, setRequests] = useState<string[]>(savedRequests(role))
  const requestAvailable = REQUEST_PERMISSION_IDS.every((id) => permissions.some((p) => p.implemented && p.id === id))

  useEffect(() => {
    setBaseRole(role)
    setIsAdministrator((role.permissions || []).some((p) => (p.name || '').toLowerCase() === 'administrator'))
    setRequests(savedRequests(role))
  }, [role])

  const requestsChanged = requests.join(',') !== savedRequests(role).join(',')
  const dirty = role.mutations_available && (isAdministrator !== savedAdministrator || requestsChanged)

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!role.mutations_available) return
    const token = getAccessToken()
    setSubmitting(true)

    try {
      // Administrator when switched on, then the chosen Request permissions.
      const permissionIds = [...(isAdministrator && adminPermission ? [adminPermission.id] : []), ...requests]

      if (!user) throw new Error('Sign in as the owner before saving.')
      await changeAdminRole({actor_uuid:user.uuid,snapshot_revision:baseRole.snapshot_revision,mutations_available:baseRole.mutations_available}, 'update', baseRole, {...valuesFromRole(baseRole),permission_ids:permissionIds})
      if (!active.current || token !== getAccessToken()) return
      success('Permissions saved successfully')
      await onUpdate()
    } catch (err) {
      if (!active.current || token !== getAccessToken()) return
      showError(`Failed to save permissions: ${(err as Error).message}`)
    } finally {
      if (active.current) setSubmitting(false)
    }
  }

  return (
    <form id="admin-role-permissions-form" onSubmit={handleSubmit} className="space-y-6">
      <RolePermissionFields administrator={isAdministrator} onAdministratorChange={setIsAdministrator} available={!!adminPermission} canGrant={isOwner} requestPermissions={requests} onRequestPermissionsChange={role.mutations_available ? setRequests : undefined} requestAvailable={requestAvailable} />
      <UnsavedChangesBar dirty={dirty} saving={submitting} onReset={() => { setIsAdministrator(savedAdministrator); setRequests(savedRequests(role)) }} formId="admin-role-permissions-form" saveLabel="Save permissions" />
    </form>
  )
}
