import { useBreadcrumbNames } from '@/hooks/useBreadcrumbNames'
import { useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faPalette, faKey, faUsers, faPen, faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useRoleDetail, useRolePermissions } from '../hooks/useRoles'
import { Button } from '@/components/ui/button'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { RoleDisplayTab } from '../components/roles/RoleDisplayTab'
import { RolePermissionsTab } from '../components/roles/RolePermissionsTab'
import { RoleMembersTab } from '../components/roles/RoleMembersTab'
import { Spinner } from '@/components/ui/spinner'
import { Badge } from '../components/ui/badge';
import { InfoButton } from '../components/common/InfoButton';
export const RoleEditPage = () => {
  const { roleId } = useParams({ from: '/admin/settings/roles/$roleId/edit' })
  const navigate = useNavigate()
  const search = useSearch({ from: '/admin/settings/roles/$roleId/edit' })
  const { role, loading, error, refresh, actor } = useRoleDetail(roleId)
  useBreadcrumbNames({ role: role?.name })
  const { permissions } = useRolePermissions()

  const activeTab = (search as any).tab || 'display'

  const handleTabChange = (value: string) => {
    navigate({ href: `/admin/settings/roles/${encodeURIComponent(roleId)}/edit?tab=${encodeURIComponent(value)}` })
  }

  const handleBack = () => {
    navigate({ to: '/admin/settings/roles' })
  }

  if (loading) {
    return (
      <div className="space-y-6">
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner className="size-4 text-muted-foreground" />
          Loading role...
        </div>
      </div>
    )
  }

  if (!role) {
    return (
      <div className="space-y-6">
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>{error ? 'Role unavailable' : 'Role not found'}</AlertTitle>
          <AlertDescription>The requested role could not be read with your current session. Return to the role list and refresh.</AlertDescription>
        </Alert>
        <Button onClick={handleBack} variant="outline">
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Role List
        </Button>
      </div>
    )
  }

  const isAutoManaged = role.is_auto_managed

  return (
    <div className="space-y-6">
      {/* Navigation */}
      <div className="flex items-center">
        <Button variant="ghost" size="sm" onClick={handleBack}>
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Role List
        </Button>
      </div>

      {/* Header */}
      <div className="space-y-4">
        <div className="flex items-center gap-4">
          <div className="flex size-12 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faPen} className="size-5 text-primary" />
          </div>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-2xl font-bold">{role.can_update ? 'Edit Role' : 'Role'}</h1>
              {isAutoManaged && <span className="flex items-center gap-1"><Badge variant="outline">Auto-managed</Badge>
                <InfoButton title="Automatically managed role"><p>This role is managed by the system. Effective access comes from its saved permissions, and the role and its members can’t be changed here.</p></InfoButton></span>}
            </div>
            <p className="text-sm text-muted-foreground">
              {role.can_update ? 'Manage display settings, permissions and members for' : 'What it looks like, what it can do and who has it:'} <strong>{role.name}</strong>
            </p>
          </div>
        </div>
      </div>

      {/* Tabs */}
      <Tabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList className="w-full justify-start overflow-x-auto">
          <TabsTrigger value="display">
            <FontAwesomeIcon icon={faPalette} className="mr-2 size-4" />
            Display Settings
          </TabsTrigger>
          <TabsTrigger value="permissions">
              <FontAwesomeIcon icon={faKey} className="mr-2 size-4" />
              Permissions
          </TabsTrigger>
          <TabsTrigger value="members">
            <FontAwesomeIcon icon={faUsers} className="mr-2 size-4" />
            Members ({role.user_count ?? 0})
          </TabsTrigger>
        </TabsList>

        <div className="mt-6 min-h-100">
          <TabsContent value="display" className="mt-0">
            <fieldset disabled={!role.mutations_available}><RoleDisplayTab key={`${actor}-${role.id}`} role={role} onUpdate={refresh} /></fieldset>
          </TabsContent>

          <TabsContent value="permissions" className="mt-0">
              <fieldset disabled={!role.mutations_available}><RolePermissionsTab key={`${actor}-${role.id}`}
                role={role}
                permissions={permissions}
                onUpdate={refresh}
              /></fieldset>
          </TabsContent>

          <TabsContent value="members" className="mt-0">
            <RoleMembersTab key={`${actor}-${role.id}`} role={role} onUpdate={refresh} />
          </TabsContent>
        </div>
      </Tabs>
    </div>
  )
}

export default RoleEditPage
