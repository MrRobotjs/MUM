import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faKey, faUsers } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { RolePermissionFields } from '@/components/roles/RolePermissionFields'
import { EVERYONE_DESCRIPTION } from '@/components/roles/roleLook'
import { UnsavedChangesBar } from '@/components/common/UnsavedChangesBar'
import { useAlerts } from '@/contexts/AlertContext'
import { useAuth } from '@/contexts/AuthContext'
import { refreshRoleViews } from '@/lib/adminRoleChanges'
import { EVERYONE_PERMISSIONS_PATH, everyoneChanged, fetchEveryonePermissions, saveEveryonePermissions } from '@/lib/everyonePermissions'

// @everyone has no look and no member list; only what everyone can do. The
// permissions below Administrator are saved; the unimplemented ones can't be given yet.
export const RoleEveryonePage = () => {
  const navigate = useNavigate()
  const { user } = useAuth()
  const { success, error: showError } = useAlerts()
  const { data: saved, error, mutate } = useSWR(EVERYONE_PERMISSIONS_PATH, fetchEveryonePermissions, { revalidateOnFocus: false })
  const [form, setForm] = useState<string[] | null>(null)
  const [saving, setSaving] = useState(false)

  // Start from what's saved, and follow it until something is changed.
  useEffect(() => { if (saved && form === null) setForm(saved.permission_ids) }, [saved, form])
  const current = form ?? saved?.permission_ids ?? []
  const dirty = Boolean(saved) && everyoneChanged(saved!.permission_ids, current)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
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
            <RolePermissionFields administrator={false} onAdministratorChange={() => {}} available={false} canGrant={false} showAdministrator={false}
              memberPermissions={current} onMemberPermissionsChange={saved ? setForm : undefined} memberAvailable />
          </TabsContent>
        </div>
      </Tabs>

      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(saved?.permission_ids ?? [])} formId="everyone-permissions-form" />
    </form>
  )
}

export default RoleEveryonePage
