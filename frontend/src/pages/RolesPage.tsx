import {getAccessToken} from '../store/authStore'
import { changeAdminRole, roleOrderPositions } from '../lib/adminRoleChanges'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { DragDropProvider, type DragEndEvent } from '@dnd-kit/react'
import { isSortable, useSortable } from '@dnd-kit/react/sortable'
import { PointerActivationConstraints, PointerSensor } from '@dnd-kit/dom'

import { useRoles, type AdminRole } from '../hooks/useRoles'
import { PageHeader } from '../components'
import { useAlerts, useTheme } from '../contexts'
import { useAuth } from '../contexts/AuthContext'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableBody,
  narrowPinnedCell,
  narrowPinnedHead,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { resolveCssVarHex } from '@/lib/themeColors'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { Spinner } from '@/components/ui/spinner'
import { useResolvedIconDefinition } from '@/hooks/useResolvedIconDefinition'
import {
  faShieldHalved,
  faEye,
  faPenToSquare,
  faTrashCan,
  faGripVertical,
  faCircleExclamation,
  faShield,
  faUsers,
} from '@fortawesome/free-solid-svg-icons'
import { EVERYONE_DESCRIPTION } from '@/components/roles/roleLook'
import { InfoButton } from '../components/common/InfoButton';

export const RolesPage = () => {
  const navigate = useNavigate()
  const { roles, loading, error, refresh, reorderAvailable, creationAvailable, actor, catalog } = useRoles()
  const { success, error: showError } = useAlerts()
  const { theme } = useTheme()
  const { hasPermission } = useAuth()
  const themePrimaryHex = useMemo(
    () => resolveCssVarHex('--primary', '#3b82f6'),
    [theme]
  )

  const [sortedSnapshot, setSortedSnapshot] = useState<{actor: string | undefined; roles: AdminRole[]}>({actor: undefined, roles: []})
  const sortedRoles = sortedSnapshot.actor === actor && !error ? sortedSnapshot.roles : []
  const setSortedRoles = (next: AdminRole[]) => setSortedSnapshot({actor, roles: next})
  const [reordering, setReordering] = useState(false)

  const currentActor = useRef(actor)
  currentActor.current = actor
  useEffect(() => {setReordering(false)}, [actor])

  useEffect(() => {
    // Highest first, as everywhere else roles are listed; larger positions rank higher.
    setSortedRoles([...roles].sort((a, b) => b.position - a.position))
  }, [roles, actor])


  const handleCreate = () => {
    if (!creationAvailable) return
    navigate({ to: '/admin/settings/roles/new' })
  }

  const handleEdit = (role: AdminRole) => {
    navigate({
      href: `/admin/settings/roles/${encodeURIComponent(role.id)}/edit`,
    })
  }

  const handleDelete = async (role: AdminRole) => {
    if (!role.can_delete) return
    if (role.is_auto_managed) {
      showError('Cannot delete an auto-managed role')
      return
    }

    const members = role.user_count ?? 0
    if (!window.confirm(members > 0
      ? `Delete role "${role.name}"? ${members} ${members === 1 ? 'person loses' : 'people lose'} this role.`
      : `Delete role "${role.name}"?`)) {
      return
    }

    const runActor=actor, token=getAccessToken()
    try {
      if (!catalog || !role.can_delete) return
      await changeAdminRole(catalog, 'delete', role)
      if (currentActor.current!==runActor || token!==getAccessToken()) return
      success('Role deleted successfully')
      await refresh()
    } catch (err) {
      if (currentActor.current!==runActor || token!==getAccessToken()) return
      showError(`Failed to delete role: ${(err as Error).message}`)
    }
  }

  const commitReorder = async (orderedRoles: AdminRole[]) => {
    if (!reorderAvailable || !catalog) return
    const runActor=actor, token=getAccessToken()
    setReordering(true)
    try {
      await changeAdminRole(catalog, 'reorder', undefined, undefined, orderedRoles.map(role => ({id: role.id, position: role.position})))
      if (currentActor.current!==runActor || token!==getAccessToken()) return
      success('Role order updated')
      await refresh()
    } catch (err) {
      if (currentActor.current!==runActor || token!==getAccessToken()) return
      showError(`Failed to reorder roles: ${(err as Error).message}`)
      await refresh()
    } finally { if (currentActor.current===runActor) setReordering(false) }
  }

  const handleDragEnd = async (event: DragEndEvent) => {
    if (!reorderAvailable || event.canceled) return
    // The sortable source reports where the drag started and where it dropped.
    const { source } = event.operation
    if (!isSortable(source)) return
    const oldIndex = source.initialIndex
    const newIndex = source.index
    if (oldIndex === newIndex || sortedRoles[oldIndex]?.id.toString() !== String(source.id) || !sortedRoles[newIndex]) {
      return
    }

    const sourceRole = sortedRoles[oldIndex]
    const targetRole = sortedRoles[newIndex]
    if (!sourceRole.can_reorder || !targetRole.can_reorder) {
      return
    }

    const originalPositions = new Map(sortedRoles.map((role) => [role.id, role.position]))
    const movable=sortedRoles.filter(role=>role.can_reorder)
    const reorderedMovable=[...movable]
    reorderedMovable.splice(movable.findIndex(role=>role.id===targetRole.id),0,...reorderedMovable.splice(movable.findIndex(role=>role.id===sourceRole.id),1))
    let movableIndex=0
    const moved=sortedRoles.map(role=>role.can_reorder?reorderedMovable[movableIndex++]:role)
    let positions: {id:string;position:number}[]
    // The list shows the highest role first; positions are handed out lowest first.
    try { positions=roleOrderPositions(sortedRoles,moved.map(role=>role.id).reverse()) }
    catch (error) { showError((error as Error).message); return }
    const newPositions = new Map(positions.map(entry => [entry.id, entry.position]))
    const reordered = moved.map(role => ({...role,position:newPositions.get(role.id) ?? role.position}))

    setSortedRoles(reordered)

    const changedRoles = reordered.filter(
      (role) => role.position !== (originalPositions.get(role.id) ?? role.position)
    )
    if (changedRoles.length === 0) {
      return
    }

    await commitReorder(reordered)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Roles"
        description="One ranked list of roles for everyone. A role's permissions decide what people can do. Their highest role decides who they can manage, even if it has no permissions."
        actions={<><Button variant="outline" onClick={() => void refresh()} disabled={loading}>Refresh Roles</Button>{hasPermission('create_roles') && <Button onClick={handleCreate} disabled={!creationAvailable}>Create Role</Button>}</>}
      />

      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Failed to load roles</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      ) : null}

      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faShield} className="size-5 text-primary" />
            </div>
            <div>
              <div className="mb-1 flex items-center gap-1">
                <CardTitle className="text-xl font-semibold">Existing Roles</CardTitle>
                <InfoButton title="Role hierarchy">
                  <p>Higher positions have more authority. Creating, editing and changing members of roles follow your place in the hierarchy.</p>
                  <p>Reordering keeps protected and unmanaged roles where they are.</p>
                </InfoButton>
              </div>
              <CardDescription>Highest first. A role without permissions is a label you can give anyone.</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {loading ? (
            <div className="flex items-center justify-center py-12">
              <Spinner className="size-4 text-muted-foreground" />
            </div>
          ) : (
            <div className="w-full min-w-0 rounded-lg border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-12"></TableHead>
                    <TableHead>Role</TableHead>
                    <TableHead className="max-md:hidden">Color</TableHead>
                    <TableHead>Permissions</TableHead>
                    <TableHead>Members</TableHead>
                    <TableHead className="max-md:hidden">Position</TableHead>
                    <TableHead className={cn(narrowPinnedHead, 'text-right')}>Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {sortedRoles.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={7} className="py-8 text-center">
                        <div className="text-muted-foreground">
                          <FontAwesomeIcon icon={faShieldHalved} className="mb-2 text-2xl text-muted-foreground/30" />
                          <p className="text-sm">No roles yet. The owner always has full access.</p>
                        </div>
                      </TableCell>
                    </TableRow>
                  ) : (
                    <DragDropProvider
                      // The default sensors stay (keyboard included); pointer drags
                      // start after 8px with a mouse or pen, or a 100ms hold on touch.
                      sensors={(defaults) => [
                        ...defaults.filter((sensor) => sensor !== PointerSensor),
                        rolePointerSensor,
                      ]}
                      onDragEnd={(event) => void handleDragEnd(event)}
                    >
                      {sortedRoles.map((role, index) => (
                        <SortableRoleRow
                          key={role.id}
                          role={role}
                          index={index}
                          themePrimaryHex={themePrimaryHex}
                          disabled={!reorderAvailable || !role.can_reorder || reordering}
                          onEdit={handleEdit}
                          onDelete={handleDelete}
                          canDelete={hasPermission('delete_roles')}
                        />
                      ))}
                    </DragDropProvider>
                  )}
                  <EveryoneRow canEdit={hasPermission('edit_everyone')} onOpen={() => navigate({ to: '/admin/settings/roles/everyone' })} />
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>

    </div>
  )
}

// @everyone: what every account can do before its roles add more. It is always
// last, can't be moved or deleted, and everyone holds it.
const EveryoneRow = ({ canEdit, onOpen }: { canEdit: boolean; onOpen: () => void }) => (
  <TableRow className="group">
    <TableCell className="w-12" />
    <TableCell>
      <div className="flex items-center gap-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full border-2 border-border bg-muted/40">
          <FontAwesomeIcon icon={faUsers} className="text-muted-foreground" />
        </div>
        <div className="min-w-0 max-w-50 md:max-w-none">
          <div className="truncate font-medium">@everyone</div>
          <p className="truncate text-sm text-muted-foreground">{EVERYONE_DESCRIPTION}</p>
        </div>
      </div>
    </TableCell>
    <TableCell className="max-md:hidden">
      <span className="text-xs text-muted-foreground">None</span>
    </TableCell>
    <TableCell>
      <span className="text-sm text-muted-foreground">0</span>
    </TableCell>
    <TableCell>
      <span className="text-sm text-muted-foreground">Everyone</span>
    </TableCell>
    <TableCell className="max-md:hidden">
      <span className="text-sm text-muted-foreground">Last</span>
    </TableCell>
    <TableCell className={cn(narrowPinnedCell, 'text-right')}>
      <Button variant="ghost" size="sm" onClick={onOpen}>
        <FontAwesomeIcon icon={canEdit ? faPenToSquare : faEye} className="mr-1 size-3" />
        <span className="hidden md:inline">{canEdit ? 'Edit' : 'View'}</span>
      </Button>
    </TableCell>
  </TableRow>
)

const rolePointerSensor = PointerSensor.configure({
  activationConstraints: (event) =>
    event.pointerType === 'touch'
      ? [new PointerActivationConstraints.Delay({ value: 100, tolerance: 8 })]
      : [new PointerActivationConstraints.Distance({ value: 8 })],
})

interface SortableRoleRowProps {
  role: AdminRole
  index: number
  disabled: boolean
  themePrimaryHex: string
  onEdit: (role: AdminRole) => void
  onDelete: (role: AdminRole) => void
  canDelete: boolean
}

const SortableRoleRow = ({ role, index, disabled, onEdit, onDelete, canDelete, themePrimaryHex }: SortableRoleRowProps) => {
  // The row is the sortable element; dragging starts only from the grip button.
  // dnd-kit moves and animates the row itself while it is dragged.
  const { ref, handleRef, isDragging } = useSortable({
    id: role.id.toString(),
    index,
    disabled,
  })

  const style: React.CSSProperties = {
    userSelect: disabled ? undefined : 'none',
    WebkitUserSelect: disabled ? undefined : 'none',
    position: 'relative',
    zIndex: isDragging ? 5 : undefined,
  }

  const permissionCount = role.permissions?.length ?? 0
  const resolvedIconDef = useResolvedIconDefinition(role.icon)

  return (
    <TableRow
      ref={ref}
      style={style}
      className={cn('group relative', isDragging && 'bg-primary/5 shadow-lg')}
    >
      <TableCell className="w-12">
        <button
          type="button"
          className={cn(
            // The padding makes it easy to hold with a finger without moving the icon.
            '-m-3 flex items-center justify-center p-3 text-muted-foreground',
            disabled ? 'cursor-default opacity-40' : 'cursor-grab active:cursor-grabbing touch-none'
          )}
          ref={handleRef}
          aria-label={`Reorder ${role.name}`}
        >
          <FontAwesomeIcon icon={faGripVertical} className="size-5" />
        </button>
      </TableCell>
      <TableCell>
        <div className="flex items-center gap-3">
          <div
            className="flex size-10 shrink-0 items-center justify-center rounded-full border-2"
              style={{
                backgroundColor: `${role.color || themePrimaryHex}20`,
                borderColor: `${role.color || themePrimaryHex}40`,
              }}
          >
              <FontAwesomeIcon
                icon={resolvedIconDef ?? faShieldHalved}
                style={{ color: role.color || themePrimaryHex }}
              />
          </div>
          <div className="min-w-0 max-w-50 md:max-w-none">
            <div className="flex items-center gap-2">
              <div className="truncate font-medium">{role.name}</div>
              {role.is_auto_managed && <Badge variant="secondary">Auto-managed</Badge>}
            </div>
            {role.description && (
              <p className="truncate text-sm text-muted-foreground">{role.description}</p>
            )}
          </div>
        </div>
      </TableCell>
      <TableCell className="max-md:hidden">
        {role.color ? (
          <div className="flex items-center gap-2">
            <span
              className="size-6 rounded-full border-2 border-border"
              style={{ backgroundColor: role.color }}
            />
            <span className="font-mono text-xs text-muted-foreground">{role.color}</span>
          </div>
        ) : (
          <span className="text-xs text-muted-foreground">Default</span>
        )}
      </TableCell>
      <TableCell>
        <span className="text-sm text-muted-foreground">
          {permissionCount}
        </span>
      </TableCell>
      <TableCell>
        <span className="text-sm text-muted-foreground">
          {role.user_count ?? 0}
        </span>
      </TableCell>
      <TableCell className="max-md:hidden">
        <span className="text-sm text-muted-foreground">
          {role.position}
        </span>
      </TableCell>
      <TableCell className={cn(narrowPinnedCell, 'text-right')}>
        <div className="flex items-center justify-end gap-2">
          <Button variant="ghost" size="sm" onClick={() => onEdit(role)}>
            <FontAwesomeIcon icon={role.can_update || role.member_changes_available ? faPenToSquare : faEye} className="mr-1 size-3" />
            <span className="hidden md:inline">{role.can_update || role.member_changes_available ? 'Edit' : 'View'}</span>
          </Button>
          {canDelete && !role.is_auto_managed && (
            <Button
              variant="ghost"
              size="sm"
              className="text-destructive hover:bg-destructive/10"
              disabled={!role.can_delete}
              onClick={() => onDelete(role)}
            >
              <FontAwesomeIcon icon={faTrashCan} className="mr-1 size-3" />
              <span className="hidden md:inline">Delete</span>
            </Button>
          )}
        </div>
      </TableCell>
    </TableRow>
  )
}

export default RolesPage
