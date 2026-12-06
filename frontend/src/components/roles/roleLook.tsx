import { useMemo } from 'react'
import { useTheme } from '../../contexts'
import { resolveCssVarHex } from '@/lib/themeColors'
import type { LookFormText } from './RoleLookForm'

/** The words the role look form uses, on the Create Role page and the Display tab. */
export const roleLookText: LookFormText = {
  heading: 'Visual Display',
  headingDescription: 'Customize how this role badge appears to users',
  headingInfo: <p>These settings change how the role badge looks. What the role can do is set on the Permissions tab.</p>,
  settings: 'Role Settings',
  settingsDescription: 'The role name, colors, and icon style.',
  name: 'Role Name',
  namePlaceholder: 'Moderator',
  color: 'Role Color',
}

/** The theme's primary colour, which a role without its own colour is saved with. */
export const useRoleDefaultColor = () => {
  const { theme } = useTheme()
  const hex = useMemo(() => resolveCssVarHex('--primary', '#3b82f6'), [theme])
  return { hex, label: 'Default color', value: hex }
}

/** Who @everyone covers. The owner already has full access. */
export const EVERYONE_DESCRIPTION = 'Everyone: MUM accounts and server accounts'
