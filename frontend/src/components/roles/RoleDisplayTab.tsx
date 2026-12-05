import {getAccessToken} from '../../store/authStore'
import {changeAdminRole, valuesFromRole} from '../../lib/adminRoleChanges'
import {useAuth} from '../../contexts/AuthContext'
import { useEffect, useRef } from 'react'
import { AdminRole } from '../../hooks/useRoles'
import { useAlerts } from '../../contexts'
import { RoleLookForm, type LookValues } from './RoleLookForm'
import { roleLookText, useRoleDefaultColor } from './roleLook'

interface RoleDisplayTabProps {
  role: AdminRole
  onUpdate: () => Promise<void>
}

// How the role looks; saving uses the role change rules.
export const RoleDisplayTab = ({ role, onUpdate }: RoleDisplayTabProps) => {
  const { success, info, error: showError } = useAlerts()
  const {user} = useAuth()
  const active = useRef(true)
  useEffect(() => {active.current=true;return()=>{active.current=false}}, [])
  const defaultColor = useRoleDefaultColor()

  const saved: LookValues = { name: role.name, description: role.description || '', color: role.color || defaultColor.hex, icon: role.icon || '', badge_style: role.badge_style || 'default' }

  const save = async (values: LookValues) => {
    if (!role.mutations_available) return
    // The server refuses an unchanged save; say so instead of sending it.
    if ((Object.keys(saved) as Array<keyof LookValues>).every((key) => saved[key] === values[key])) {
      info('No changes to save')
      return
    }
    const token = getAccessToken()
    try {
      if (!user) throw new Error('Sign in as the owner before saving.')
      await changeAdminRole({actor_uuid:user.uuid,snapshot_revision:role.snapshot_revision,mutations_available:role.mutations_available}, 'update', role, {...valuesFromRole(role),name:values.name,description:values.description || null,color:values.color || null,icon:values.icon || null,badge_style:values.badge_style as LookBadgeStyle})
      if (!active.current || token !== getAccessToken()) return
      success('Display settings saved successfully')
      await onUpdate()
    } catch (err) {
      if (!active.current || token !== getAccessToken()) return
      showError(`Failed to save settings: ${(err as Error).message}`)
    }
  }

  return (
    <RoleLookForm
      // A fresh role read starts the form again from what's saved.
      key={`${role.snapshot_revision}:${defaultColor.hex}`}
      formId="admin-role-display-form"
      text={roleLookText}
      saved={saved}
      canSave={role.mutations_available}
      defaultColor={defaultColor}
      onSave={save}
    />
  )
}

type LookBadgeStyle = AdminRole['badge_style']
