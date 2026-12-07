import { useNavigate } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faKey, faUsers } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { RolePermissionFields } from '@/components/roles/RolePermissionFields'
import { EVERYONE_DESCRIPTION } from '@/components/roles/roleLook'

// @everyone has no look and no member list; only what everyone can do.
// None of those permissions can be changed yet, so there is nothing to save.
export const RoleEveryonePage = () => {
  const navigate = useNavigate()

  return (
    <div className="space-y-6">
      <div className="flex items-center">
        <Button variant="ghost" size="sm" onClick={() => navigate({ to: '/admin/settings/roles' })}>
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

      <Tabs value="permissions">
        <TabsList className="w-full justify-start overflow-x-auto">
          <TabsTrigger value="permissions">
            <FontAwesomeIcon icon={faKey} className="mr-2 size-4" />
            Permissions
          </TabsTrigger>
        </TabsList>

        <div className="mt-6 min-h-100">
          <TabsContent value="permissions" className="mt-0">
            <RolePermissionFields administrator={false} onAdministratorChange={() => {}} available={false} canGrant={false} showAdministrator={false} requestPermissions={[]} requestAvailable />
          </TabsContent>
        </div>
      </Tabs>
    </div>
  )
}

export default RoleEveryonePage
