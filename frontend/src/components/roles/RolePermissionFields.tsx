import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import {
  faBook,
  faCircleInfo,
  faFilm,
  faTriangleExclamation,
  faLock,
  faPlay,
  faServer,
  faShieldHalved,
  faTicketSimple,
  faUserShield,
  faUsersGear
} from '@fortawesome/free-solid-svg-icons'
import { InfoButton } from '../common/InfoButton'
import { useRolePermissions } from '@/hooks/useRoles'
import { MEMBER_PERMISSION_GROUPS, MEMBER_PERMISSION_IDS, PASSWORD_PERMISSION_IDS, changeRolePermission, groupToggle, includedBy, removalStatus } from '@/lib/rolePermissions'

// Define the permission structure matching the backend
const PERMISSIONS_STRUCTURE: Record<
  string,
  {
    label: string
    icon: string
    children: Record<string, { label: string; description: string }>
  }
> = {
  Users: {
    label: 'Users',
    icon: 'user-shield',
    children: {
      view_user: { label: 'View User', description: 'Can view user profile.' },
      create_users: {
        label: 'Create Users',
        description: "Can add MUM accounts for people who aren't on any of your servers.",
      },
      edit_user: {
        label: 'Edit User',
        description: 'Can edit user details, notes, whitelists, and library access.',
      },
      delete_user: {
        label: 'Delete User',
        description: 'Can permanently remove users from MUM and the Plex server.',
      },
      purge_users: { label: 'Purge Users', description: 'Can use the inactivity purge feature.' },
      edit_users: {
        label: 'Edit Users',
        description: 'Can edit selected users at once, such as library access and expiry.',
      },
    },
  },
  Invites: {
    label: 'Invites',
    icon: 'ticket',
    children: {
      create_invites: { label: 'Create Invites', description: 'Can create new invite links.' },
      delete_invites: { label: 'Delete Invites', description: 'Can delete existing invite links.' },
      edit_invites: {
        label: 'Edit Invites',
        description: 'Can modify settings for existing invites.',
      },
    },
  },
  Roles: {
    label: 'Roles',
    icon: 'users-gear',
    children: {
      create_role: { label: 'Create Role', description: 'Can create new roles.' },
      edit_role: {
        label: 'Edit Role Permissions',
        description: "Can edit a role's name, color, and permissions.",
      },
      delete_role: { label: 'Delete Roles', description: 'Can delete roles that are not in use.' },
    },
  },
  Streams: {
    label: 'Streams',
    icon: 'play',
    children: {
      view_streaming: {
        label: 'View Streams',
        description: 'Can access the "Active Streams" page.',
      },
      kill_stream: { label: 'Terminate Stream', description: "Can stop a user's active stream." },
    },
  },
  Libraries: {
    label: 'Libraries',
    icon: 'library',
    children: {
      view_libraries: {
        label: 'View Libraries',
        description: 'Can access the libraries page and view library information.',
      },
      sync_libraries: {
        label: 'Sync Libraries',
        description: 'Can synchronize libraries from media servers.',
      },
    },
  },
  MediaServers: {
    label: 'Media Servers',
    icon: 'server',
    children: {
      view_servers: {
        label: 'View Servers',
        description: 'Can access the "Media Servers" page to view configured servers.',
      },
      edit_servers: {
        label: 'Edit Servers',
        description: 'Can add, edit, or remove media server configurations.',
      },
    },
  },
}

const PERMISSION_ICON_MAP: Record<string, IconDefinition> = {
  'user-shield': faUserShield,
  ticket: faTicketSimple,
  'users-gear': faUsersGear,
  play: faPlay,
  library: faBook,
  server: faServer,
}

const GROUP_ICONS: Record<(typeof MEMBER_PERMISSION_GROUPS)[number]['key'], IconDefinition> = { request: faFilm, issues: faTriangleExclamation }

interface RolePermissionFieldsProps {
  /** Whether the role grants Administrator in this form. */
  administrator: boolean
  onAdministratorChange: (administrator: boolean) => void
  /** Whether the server offers the Administrator permission. */
  available: boolean
  /** Only the owner gives Administrator; others may only turn it off. */
  canGrant: boolean
  /** @everyone never holds Administrator, so it leaves that card out. */
  showAdministrator?: boolean
  /** The permission IDs below Administrator this role holds in the form. */
  memberPermissions: readonly string[]
  /** Left out where they can't be changed. */
  onMemberPermissionsChange?: (ids: string[]) => void
  /** Whether the server offers the permissions below Administrator. */
  memberAvailable: boolean
}

// What a role can do, shared by the Create Role page and the Permissions tab.
export const RolePermissionFields = ({ administrator, onAdministratorChange, available, canGrant, showAdministrator = true, memberPermissions, onMemberPermissionsChange, memberAvailable }: RolePermissionFieldsProps) => {
  const { requestMediaRemovalAvailable } = useRolePermissions()
  const memberEditable = memberAvailable && onMemberPermissionsChange !== undefined
  // Keep the editor's order whatever order the role was saved in.
  const setGroup = (ids: readonly string[], on: boolean) =>
    onMemberPermissionsChange?.(MEMBER_PERMISSION_IDS.filter((p) => (ids.includes(p) ? on : memberPermissions.includes(p))))
  const setPermission = (id: string, on: boolean) => onMemberPermissionsChange?.(changeRolePermission(memberPermissions, id, on))
  const row = (permission: { id: string; label: string; description: string }) => {
    // While a managing permission is on, what it includes shows on and can't be switched.
    const included = includedBy(memberPermissions, permission.id)
    const removal = permission.id === 'remove_requested_media'
    const status = removal ? removalStatus(memberPermissions, requestMediaRemovalAvailable) : undefined
    const inactiveRemoval = status !== undefined
    const disabled = !memberEditable || included !== undefined
    return (
      <Label
        key={permission.id}
        className={!disabled ? 'flex cursor-pointer items-start gap-3 rounded-lg p-3' : memberEditable ? 'flex cursor-not-allowed items-start gap-3 rounded-lg p-3' : 'flex cursor-not-allowed items-start gap-3 rounded-lg p-3 opacity-50'}
      >
        <Switch
          checked={included !== undefined || memberPermissions.includes(permission.id)}
          onCheckedChange={(checked) => setPermission(permission.id, checked === true)}
          className={inactiveRemoval ? 'mt-1 cursor-pointer opacity-65 grayscale' : 'mt-1'}
          disabled={disabled}
        />
        <div className="flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className={inactiveRemoval ? 'text-sm font-medium text-muted-foreground' : 'text-sm font-medium'}>{permission.label}</span>
            {PASSWORD_PERMISSION_IDS.includes(permission.id) && <Badge variant={showAdministrator ? 'secondary' : 'warning'}>MUM password</Badge>}
          </div>
          <p className={inactiveRemoval ? 'mt-1 text-xs text-muted-foreground dark:opacity-90' : 'mt-1 text-xs text-muted-foreground'}>{included ? `Included with ${included}.` : permission.description}</p>
          {status && <p className="mt-1 text-xs text-muted-foreground">{status}</p>}
        </div>
      </Label>
    )
  }
  return (
    <div className="space-y-6">
      {/* Permissions Overview Section */}
      <div className="rounded-lg border border-border bg-surface p-6">
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-green-100/20">
            <FontAwesomeIcon icon={faShieldHalved} className="size-5 text-green-600 dark:text-green-400" />
          </div>
          <div>
            <div className="mb-1 flex items-center gap-1">
              <h2 className="text-xl font-semibold">Role Permissions</h2>
              <InfoButton title="Permission guidelines">
                <p>Administrator grants full access across the admin dashboard. Other legacy permissions are deprecated and shown for reference only.</p>
              </InfoButton>
            </div>
            <p className="text-sm text-muted-foreground">
              Configure what actions members of this role can perform
            </p>
          </div>
        </div>
        {/* Said once here; the badge marks each permission it is about. */}
        {showAdministrator ? (
          <p className="mt-4 text-xs text-muted-foreground">Permissions marked MUM password work only for members who have one. Others keep the role, and these start when they set one.</p>
        ) : (
          <Alert variant="warning" className="mt-4">
            <FontAwesomeIcon icon={faTriangleExclamation} />
            <AlertDescription>Permissions marked MUM password manage other people’s requests and issues. Turning one on here gives it to every account with a MUM password.</AlertDescription>
          </Alert>
        )}
      </div>

      {/* Administrator Permission */}
      {showAdministrator && <div className="rounded-lg border border-border bg-surface p-6">
        <div className="mb-2 flex items-center gap-3">
          <div className="flex size-8 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faLock} className="text-primary" />
          </div>
          <div className="flex-1">
            <h3 className="text-lg font-semibold">Administrator</h3>
            <p className="text-sm text-muted-foreground">Full administrative access to all features</p>
            {/* Permissions that manage MUM work only once the person has a MUM password. */}
            <p className="mt-1 text-xs text-muted-foreground">Needs a MUM password: someone without one keeps the role, and their admin access starts when they set one.</p>
          </div>
          {/* Only the owner gives this permission; others may only turn it off. */}
          <Switch
            checked={administrator}
            onCheckedChange={(checked) => onAdministratorChange(checked === true)}
            disabled={!available || (!canGrant && !administrator)}
          />
        </div>
        {!available && (
          <p className="text-xs text-muted-foreground">No Administrator permission available. Contact your server admin.</p>
        )}
        <Alert variant="warning" className="mt-3">
          <FontAwesomeIcon icon={faTriangleExclamation} />
          <AlertTitle>Full access</AlertTitle>
          <AlertDescription>
            Administrators can do everything the owner can — manage users, servers, invites, roles and removals — except act against the owner or administrators ranked at or above them. Only the owner can delete, deactivate or remove the server accounts of an administrator, and only the owner can give this permission. Give it only to people you fully trust.
          </AlertDescription>
        </Alert>
      </div>}

      {/* Request and Issues: what members can do */}
      {MEMBER_PERMISSION_GROUPS.map((group) => {
        const permissions = group.permissions
        const toggle = groupToggle(permissions.map((p) => p.id as string), memberPermissions)
        const branch = (permission: (typeof permissions)[number]): React.ReactNode => {
          const children = permissions.filter((child) => 'parent' in child && child.parent === permission.id)
          return (
            <div key={permission.id} className="space-y-3">
              {row(permission)}
              {children.length ? <div className="ml-6 space-y-3 border-l-2 border-border pl-4">{children.map(branch)}</div> : null}
            </div>
          )
        }
        return (
          <div key={group.key} className="rounded-lg border border-border bg-surface p-6">
            <div className="mb-4 flex items-center gap-3">
              <Label className="flex cursor-pointer items-center gap-3">
                <Checkbox
                  checked={toggle.all}
                  onCheckedChange={(checked) => setGroup(toggle.ids, checked === true)}
                  disabled={!memberEditable}
                  aria-label={`All ${group.title.toLowerCase()} permissions`}
                />
                <div className="flex items-center gap-3">
                  <div className="flex size-8 items-center justify-center rounded-full bg-primary/20">
                    <FontAwesomeIcon icon={GROUP_ICONS[group.key]} className="text-sm text-primary" />
                  </div>
                  <div>
                    <h3 className="text-lg font-semibold">{group.title}</h3>
                    <p className="text-xs text-muted-foreground">{group.hint}</p>
                  </div>
                </div>
              </Label>
            </div>
            <div className="ml-11 space-y-3">
              {permissions.filter((permission) => !('parent' in permission)).map(branch)}
            </div>
            {!memberAvailable && (
              <p className="text-xs text-muted-foreground">{group.title} permissions are not available on this server.</p>
            )}
          </div>
        )
      })}

      {/* Permission Categories */}
      <div className="space-y-4">
        {Object.entries(PERMISSIONS_STRUCTURE).map(([category, data]) => {
          const categoryIcon = PERMISSION_ICON_MAP[data.icon] ?? faCircleInfo

          return (
            <div key={category} className="rounded-lg border border-border bg-surface p-6">
              {/* Category Header */}
              <div className="mb-4 flex items-center gap-3">
                <Label className="flex cursor-pointer items-center gap-3">
                  <Checkbox
                    checked={false}
                    onCheckedChange={() => {}}
                    disabled
                  />
                  <div className="flex items-center gap-3">
                    <div className="flex size-8 items-center justify-center rounded-full bg-primary/20">
                      <FontAwesomeIcon icon={categoryIcon} className="text-sm text-primary" />
                    </div>
                    <div>
                      <h3 className="text-lg font-semibold">{data.label}</h3>
                      <p className="text-xs text-muted-foreground">Not implemented as a separate permission</p>
                    </div>
                  </div>
                </Label>
              </div>

              {/* Individual Permissions */}
              <div className="ml-11 space-y-3">
                {Object.entries(data.children).map(([permKey, permData]) => {
                  return (
                    <Label
                      key={permKey}
                      className="flex cursor-not-allowed items-start gap-3 rounded-lg p-3 opacity-50"
                      title={permData.description}
                    >
                      <Switch
                        checked={false}
                        onCheckedChange={() => {}}
                        className="mt-1"
                        disabled
                      />
                      <div className="flex-1">
                        <span className="block text-sm font-medium">{permData.label}</span>
                        <p className="mt-1 text-xs text-muted-foreground">{permData.description}</p>
                      </div>
                    </Label>
                  )
                })}
              </div>
            </div>
          )
        })}
      </div>

    </div>
  )
}
