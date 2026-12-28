import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faKey, faTriangleExclamation, faUsers } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { RolePermissionFields } from '@/components/roles/RolePermissionFields'
import { EVERYONE_DESCRIPTION } from '@/components/roles/roleLook'
import { UnsavedChangesBar } from '@/components/common/UnsavedChangesBar'
import { useAlerts } from '@/contexts/AlertContext'
import { useAuth } from '@/contexts/AuthContext'
import { refreshRoleViews } from '@/lib/adminRoleChanges'
import { EVERYONE_PERMISSIONS_PATH, everyoneChanged, fetchEveryonePermissions, saveEveryonePermissions } from '@/lib/everyonePermissions'
import { MANAGING_PERMISSION_IDS, permissionLabel } from '@/lib/rolePermissions'

// @everyone has no look and no member list; only what everyone can do.
export const RoleEveryonePage = () => {
  const navigate = useNavigate()
  const { user, hasPermission } = useAuth()
  const { success, error: showError } = useAlerts()
  const { data: saved, error, mutate } = useSWR(EVERYONE_PERMISSIONS_PATH, fetchEveryonePermissions, { revalidateOnFocus: false })
  const [form, setForm] = useState<string[] | null>(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)

  // Start from what's saved, and follow it until something is changed.
  useEffect(() => { if (saved && form === null) setForm(saved.permission_ids) }, [saved, form])
  const current = form ?? saved?.permission_ids ?? []
  const dirty = Boolean(saved) && everyoneChanged(saved!.permission_ids, current)

  const editable = Boolean(saved) && hasPermission('edit_everyone')
  // What manages MUM and is new to everyone is confirmed before it is saved.
  const newlyManaging = current.filter((id) => !saved?.permission_ids.includes(id) && (id === 'admin' || MANAGING_PERMISSION_IDS.includes(id)))
  const names = newlyManaging.includes('admin') ? ['Administrator'] : newlyManaging.map(permissionLabel)

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (newlyManaging.length > 0) setConfirming(true)
    else void save()
  }
  const save = async () => {
    setConfirming(false)
    if (!saved || !user || !dirty) return
    setSaving(true)
    try {
      const next = await saveEveryonePermissions(user.uuid, saved, current)
      await mutate(next, { revalidate: false })
      setForm(next.permission_ids)
      refreshRoleViews(user.uuid)
      success('@everyone saved.')
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form id="everyone-permissions-form" onSubmit={submit} className="space-y-6">
      <div className="flex items-center">
        <Button type="button" variant="ghost" size="sm" onClick={() => navigate({ to: '/admin/settings/roles' })}>
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Role List
        </Button>
      </div>

      <div className="flex items-center gap-4">
        <div className="flex size-12 shrink-0 items-center justify-center rounded-full bg-primary/20">
          <FontAwesomeIcon icon={faUsers} className="size-5 text-primary" />
        </div>
        <div>
          <h1 className="text-2xl font-bold">@everyone</h1>
          <p className="text-sm text-muted-foreground">
            {EVERYONE_DESCRIPTION}. What everyone can do before their roles add more.
          </p>
        </div>
      </div>

      {error ? <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert> : null}

      <Tabs value="permissions">
        <TabsList className="w-full justify-start overflow-x-auto">
          <TabsTrigger value="permissions">
            <FontAwesomeIcon icon={faKey} className="mr-2 size-4" />
            Permissions
          </TabsTrigger>
        </TabsList>

        <div className="mt-6 min-h-100">
          <TabsContent value="permissions" className="mt-0">
            <RolePermissionFields
              everyone
              administrator={current.includes('admin')}
              onAdministratorChange={editable ? (on) => setForm(on ? [...current, 'admin'] : current.filter((id) => id !== 'admin')) : undefined}
              memberPermissions={current.filter((id) => id !== 'admin')}
              onMemberPermissionsChange={editable ? (ids) => setForm(current.includes('admin') ? [...ids, 'admin'] : ids) : undefined}
            />
          </TabsContent>
        </div>
      </Tabs>

      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(saved?.permission_ids ?? [])} formId="everyone-permissions-form" />
      <ResponsiveDialog
        open={confirming}
        onOpenChange={setConfirming}
        size="sm"
        icon={faTriangleExclamation}
        title="Give this to everyone?"
        description="These permissions manage MUM, and every account would have them."
        footer={<>
          <Button type="button" variant="outline" onClick={() => setConfirming(false)}>Cancel</Button>
          <Button type="button" variant="destructive" onClick={() => void save()}>Give to everyone</Button>
        </>}
      >
        <p className="text-sm">{names.join(', ')}</p>
        <p className="mt-3 text-sm text-muted-foreground">To give this to some people only, cancel and use a role.</p>
      </ResponsiveDialog>
    </form>
  )
}

export default RoleEveryonePage
