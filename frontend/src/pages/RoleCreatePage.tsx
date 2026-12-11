import { useEffect, useRef, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation, faKey, faPalette, faPlus } from '@fortawesome/free-solid-svg-icons'
import { getAccessToken } from '../store/authStore'
import { changeAdminRole, type RoleValues } from '../lib/adminRoleChanges'
import { useRolePermissions, useRoles } from '../hooks/useRoles'
import { useAlerts } from '../contexts'
import { useAuth } from '../contexts/AuthContext'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { UnsavedChangesBar } from '@/components/common/UnsavedChangesBar'
import { RoleLookFields, type LookValues } from '@/components/roles/RoleLookForm'
import { RolePermissionFields } from '@/components/roles/RolePermissionFields'
import { roleLookText, useRoleDefaultColor } from '@/components/roles/roleLook'
import { MEMBER_PERMISSION_IDS } from '@/lib/rolePermissions'

const formId = 'role-create-form'

// A new role is set up like an existing one: how it looks on one tab, what it
// can do on the other, created together. Members are added once it exists.
export const RoleCreatePage = () => {
  const navigate = useNavigate()
  const { roles, loading, error, refresh, creationAvailable, creationMaximum, actor, catalog } = useRoles()
  const { permissions } = useRolePermissions()
  const { isOwner } = useAuth()
  const { success, error: showError } = useAlerts()
  const defaultColor = useRoleDefaultColor()

  const blank: LookValues = { name: '', description: '', color: defaultColor.hex, icon: '', badge_style: 'default' }
  const [look, setLook] = useState<LookValues>(blank)
  const [administrator, setAdministrator] = useState(false)
  const [memberPermissions, setMemberPermissions] = useState<string[]>([])
  const [tab, setTab] = useState('display')
  const [submitting, setSubmitting] = useState(false)
  const [createdId, setCreatedId] = useState<string | null>(null)

  const currentActor = useRef(actor)
  currentActor.current = actor
  const adminPermission = permissions.find((p) => p.implemented && p.name === 'administrator')
  const memberAvailable = MEMBER_PERMISSION_IDS.every((id) => permissions.some((p) => p.implemented && p.id === id))

  // The save bar shows once anything differs from a blank role, and goes away
  // once the role is created so leaving for its page isn't held.
  const changed = administrator || memberPermissions.length > 0 || (Object.keys(blank) as Array<keyof LookValues>).some((key) => blank[key] !== look[key])
  const dirty = createdId === null && creationAvailable && changed

  useEffect(() => {
    if (createdId) navigate({ href: `/admin/settings/roles/${encodeURIComponent(createdId)}/edit?tab=members` })
  }, [createdId, navigate])

  const back = () => navigate({ to: '/admin/settings/roles' })

  const reset = () => {
    setLook(blank)
    setAdministrator(false)
    setMemberPermissions([])
  }

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!creationAvailable || !catalog) return
    // The name lives on the Display tab; send the person there if it's empty.
    if (!look.name.trim()) {
      setTab('display')
      showError('Give the role a name first')
      return
    }
    const runActor = actor, token = getAccessToken()
    const top = roles.length ? Math.max(...roles.map((role) => role.position)) + 1 : 1
    setSubmitting(true)
    try {
      const values: RoleValues = {
        name: look.name,
        description: look.description || null,
        position: Math.min(top, creationMaximum ?? 0),
        color: look.color || null,
        icon: look.icon || null,
        badge_style: look.badge_style as RoleValues['badge_style'],
        permission_ids: [...(administrator && adminPermission ? [adminPermission.id] : []), ...(memberAvailable ? memberPermissions : [])],
      }
      const result = await changeAdminRole(catalog, 'create', undefined, values)
      if (currentActor.current !== runActor || token !== getAccessToken()) return
      success('Role created successfully')
      await refresh()
      setCreatedId(result.role_id ?? null)
    } catch (err) {
      if (currentActor.current !== runActor || token !== getAccessToken()) return
      showError(`Failed to create role: ${(err as Error).message}`)
    } finally {
      if (currentActor.current === runActor) setSubmitting(false)
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center">
        <Button variant="ghost" size="sm" onClick={back}>
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Role List
        </Button>
      </div>

      <div className="flex items-center gap-4">
        <div className="flex size-12 shrink-0 items-center justify-center rounded-full bg-primary/20">
          <FontAwesomeIcon icon={faPlus} className="size-5 text-primary" />
        </div>
        <div>
          <h1 className="text-2xl font-bold">Create Role</h1>
          <p className="text-sm text-muted-foreground">
            Set how the new role looks and what it can do. You can add members once it's created.
          </p>
        </div>
      </div>

      {loading ? (
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner className="size-4 text-muted-foreground" />
          Loading roles...
        </div>
      ) : error || !creationAvailable ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>{error ? 'Roles unavailable' : 'You can’t create roles'}</AlertTitle>
          <AlertDescription>
            {error ? 'The role list could not be read with your current session. Return to the role list and refresh.' : 'Your place in the role hierarchy doesn’t allow creating roles right now.'}
          </AlertDescription>
        </Alert>
      ) : (
        <form id={formId} onSubmit={handleSubmit}>
          <Tabs value={tab} onValueChange={setTab}>
            <TabsList className="w-full justify-start overflow-x-auto">
              <TabsTrigger value="display">
                <FontAwesomeIcon icon={faPalette} className="mr-2 size-4" />
                Display Settings
              </TabsTrigger>
              <TabsTrigger value="permissions">
                <FontAwesomeIcon icon={faKey} className="mr-2 size-4" />
                Permissions
              </TabsTrigger>
            </TabsList>

            <div className="mt-6 min-h-100">
              <TabsContent value="display" className="mt-0">
                <RoleLookFields text={roleLookText} values={look} onChange={setLook} defaultColor={defaultColor} />
              </TabsContent>
              <TabsContent value="permissions" className="mt-0">
                <RolePermissionFields administrator={administrator} onAdministratorChange={setAdministrator} available={!!adminPermission} canGrant={isOwner} memberPermissions={memberPermissions} onMemberPermissionsChange={setMemberPermissions} memberAvailable={memberAvailable} />
              </TabsContent>
            </div>
          </Tabs>
          <UnsavedChangesBar dirty={dirty} saving={submitting} onReset={reset} formId={formId} saveLabel="Create role" />
        </form>
      )}
    </div>
  )
}

export default RoleCreatePage
