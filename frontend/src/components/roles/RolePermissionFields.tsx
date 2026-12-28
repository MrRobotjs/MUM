import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import {
  faBook,
  faChevronDown,
  faClockRotateLeft,
  faCreditCard,
  faDownload,
  faEye,
  faFilm,
  faGear,
  faLock,
  faMagnifyingGlass,
  faPlay,
  faServer,
  faShieldHalved,
  faTicket,
  faTriangleExclamation,
  faUserShield,
  faUsersGear,
} from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { useAuth } from '@/contexts/AuthContext'
import { useRolePermissions } from '@/hooks/useRoles'
import { cn } from '@/lib/utils'
import { MEMBER_PERMISSION_GROUPS, MANAGING_PERMISSION_IDS, changeRolePermission, findPermissions, groupCount, includedBy, removalStatus, type EditorPermission, type PermissionGroup } from '@/lib/rolePermissions'

const GROUP_ICONS: Record<PermissionGroup['key'], IconDefinition> = { request: faFilm, issues: faTriangleExclamation, users: faUserShield, roles: faUsersGear, invites: faTicket, subscriptions: faCreditCard, streams: faPlay, history: faClockRotateLeft, privacy: faEye, libraries: faBook, mediaServers: faServer, arrApps: faDownload, settings: faGear }

// Marks a permission that manages MUM.
const ManagesLock = () => (
  <span role="img" aria-label="Manages MUM" title="Manages MUM" className="inline-flex text-muted-foreground">
    <FontAwesomeIcon icon={faLock} className="size-3" />
  </span>
)

interface RolePermissionFieldsProps {
  /** Whether the role grants Administrator in this form. */
  administrator?: boolean
  onAdministratorChange?: (administrator: boolean) => void
  /** What every account gets, whatever its roles: shows what that means. */
  everyone?: boolean
  /** The permission IDs below Administrator this role holds in the form. */
  memberPermissions: readonly string[]
  /** Left out where they can't be changed. */
  onMemberPermissionsChange?: (ids: string[]) => void
}

// What a role can do, shared by the Create Role page, the Permissions tab and
// the @everyone page. Administrator turns every permission on and locks it.
export const RolePermissionFields = ({ administrator = false, onAdministratorChange, everyone = false, memberPermissions, onMemberPermissionsChange }: RolePermissionFieldsProps) => {
  const { isOwner, isAdministrator, hasPermission } = useAuth()
  const { requestMediaRemovalAvailable } = useRolePermissions()
  const [search, setSearch] = useState('')
  const [open, setOpen] = useState<readonly PermissionGroup['key'][]>([])
  const groups = MEMBER_PERMISSION_GROUPS
  const found = findPermissions(groups, search)
  const searching = search.trim() !== ''

  const row = (permission: EditorPermission) => {
    // While Administrator or a managing permission is on, what it includes shows on and can't be switched.
    const included = administrator ? 'Administrator' : includedBy(memberPermissions, permission.id)
    const held = hasPermission(permission.id)
    const status = permission.id === 'remove_requested_media' && !administrator ? removalStatus(memberPermissions, requestMediaRemovalAvailable) : undefined
    const disabled = !onMemberPermissionsChange || included !== undefined || !held
    return (
      <Label
        key={permission.id}
        className={cn('flex min-h-14 items-center gap-4 py-3', disabled ? 'cursor-not-allowed' : 'cursor-pointer', permission.parent && 'ml-4 md:ml-6', permission.id === 'remove_requested_media' && 'ml-8 md:ml-12')}
      >
        <span className="min-w-0 flex-1">
          <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
            {permission.label}
            {MANAGING_PERMISSION_IDS.includes(permission.id) && <ManagesLock />}
          </span>
          <span className="mt-1 block text-xs font-normal text-muted-foreground">{included ? `Included with ${included}.` : permission.description}</span>
          {status && <span className="mt-1 block text-xs font-normal text-muted-foreground">{status}</span>}
          {onMemberPermissionsChange && !included && !held && <span className="mt-1 block text-xs font-normal text-muted-foreground">You don’t have this permission, so you can’t change it here.</span>}
        </span>
        <Switch
          checked={included !== undefined || memberPermissions.includes(permission.id)}
          // Keep the editor's order whatever order the role was saved in.
          onCheckedChange={(checked) => onMemberPermissionsChange?.(changeRolePermission(memberPermissions, permission.id, checked === true))}
          className={status ? 'opacity-65 grayscale' : undefined}
          disabled={disabled}
        />
      </Label>
    )
  }

  return (
    <div className="space-y-4">
      <Label className={cn('flex items-center gap-4 rounded-lg border border-border bg-surface p-4 md:px-6', onAdministratorChange && (isOwner || administrator && isAdministrator) ? 'cursor-pointer' : 'cursor-not-allowed')}>
        <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
          <FontAwesomeIcon icon={faShieldHalved} className="size-5 text-primary" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex items-center gap-2 text-lg font-semibold">Administrator<ManagesLock /></span>
          <span className="mt-1 block text-sm font-normal text-muted-foreground">
            {administrator ? 'Every permission is on, also ones MUM gets later.' : 'Turns every permission on, also ones MUM gets later.'} Only the owner can give this.
          </span>
        </span>
        <Switch
          checked={administrator}
          onCheckedChange={(checked) => onAdministratorChange?.(checked === true)}
          disabled={!onAdministratorChange || !isOwner && !(administrator && isAdministrator)}
        />
      </Label>

      <div className="relative">
        <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="search"
          aria-label="Find a permission"
          placeholder="Find a permission"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          // Enter would save the role this search sits in.
          onKeyDown={(event) => { if (event.key === 'Enter') event.preventDefault() }}
          className="h-11 pl-10"
        />
      </div>

      {everyone ? (
        <Alert variant="warning">
          <FontAwesomeIcon icon={faTriangleExclamation} />
          <AlertDescription>
            <p>What you turn on here, every account gets. Permissions with a lock manage MUM, so give those with a role instead unless you want everyone to have them.</p>
            <p>@everyone is ranked last. With permissions over people and roles, everyone can manage those below their own highest role. People without a role can manage nobody.</p>
          </AlertDescription>
        </Alert>
      ) : (
        <p className="text-sm text-muted-foreground"><FontAwesomeIcon icon={faLock} className="mr-2 size-3" />Manages MUM. Works for members with a MUM password, or without one if people with admin roles may sign in with their media server login.</p>
      )}

      {found.length === 0 && <p className="py-6 text-center text-sm text-muted-foreground">No permission matches that.</p>}
      {found.map((group) => {
        // The count is about the whole category, also while searching.
        const count = groupCount(groups.find((g) => g.key === group.key) ?? group, memberPermissions, administrator)
        const shown = searching || open.includes(group.key)
        return (
          <Collapsible
            key={group.key}
            open={shown}
            onOpenChange={(next) => setOpen(next ? [...open, group.key] : open.filter((key) => key !== group.key))}
            className="overflow-hidden rounded-lg border border-border bg-surface"
          >
            <CollapsibleTrigger type="button" disabled={searching} className="flex min-h-16 w-full items-center gap-3 px-4 py-3 text-left transition-colors not-disabled:hover:bg-accent/50 md:px-6">
              <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/20">
                <FontAwesomeIcon icon={GROUP_ICONS[group.key]} className="text-sm text-primary" />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block font-semibold">{group.title}</span>
                <span className="block text-xs text-muted-foreground">{group.hint}</span>
              </span>
              <span className={cn('shrink-0 text-sm', count.startsWith('0 ') ? 'text-muted-foreground' : 'font-medium text-primary')}>{count}</span>
              {!searching && <FontAwesomeIcon icon={faChevronDown} className={cn('size-3.5 text-muted-foreground transition-transform', shown && 'rotate-180')} />}
            </CollapsibleTrigger>
            <CollapsibleContent className="divide-y divide-border border-t border-border px-4 md:px-6">
              {group.permissions.map(row)}
            </CollapsibleContent>
          </Collapsible>
        )
      })}
    </div>
  )
}
