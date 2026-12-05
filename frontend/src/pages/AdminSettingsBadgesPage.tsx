import { useNavigate } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faPenToSquare, faTags, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { ServiceBadge } from '@/components/common/Badge';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Spinner } from '@/components/ui/spinner';
import { InfoButton } from '../components/common/InfoButton';
import { getServiceIcon } from '@/config/mediaServiceMetadata';
import { useBadgeCatalog, serviceLabel } from '../hooks/useBadgeCatalog';

// Badges are what each server reports about its accounts. Their looks are set
// per service; who has one is decided by server sync, never by hand.
export const AdminSettingsBadgesPage = () => {
  const navigate = useNavigate();
  const { data: catalog, error, isLoading, mutate } = useBadgeCatalog();

  return (
    <div className="space-y-6">
      <PageHeader
        title="Badges"
        description="How the badges your servers report look, for each media service"
        actions={<Button size="sm" variant="outline" disabled={isLoading} onClick={() => void mutate()}>Read saved badges</Button>}
      />

      {error && (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
          <AlertTitle>Unable to load badges</AlertTitle>
          <AlertDescription>{(error as Error).message}</AlertDescription>
        </Alert>
      )}

      {isLoading ? (
        <div className="flex items-center justify-center py-12">
          <Spinner className="size-4 text-muted-foreground" />
        </div>
      ) : catalog && catalog.services.length === 0 ? (
        <Card>
          <CardContent className="py-8 text-center text-muted-foreground">
            <FontAwesomeIcon icon={faTags} className="mb-2 text-2xl text-muted-foreground/30" />
            <p className="text-sm">Add a media server to see its badges.</p>
          </CardContent>
        </Card>
      ) : (
        catalog?.services.map((service) => (
          <Card key={service.serviceType}>
            <CardHeader>
              <div className="flex items-center gap-3">
                <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20 text-primary">
                  {getServiceIcon(service.serviceType, 'size-5')}
                </div>
                <div>
                  <div className="mb-1 flex items-center gap-1">
                    <CardTitle className="text-xl font-semibold">{serviceLabel(service.serviceType)}</CardTitle>
                    <InfoButton title="Set by your servers">
                      <p>Badges show what a {serviceLabel(service.serviceType)} server reports about an account. MUM updates them on every user sync.</p>
                      <p>They don’t grant any permissions. You can change how they look.</p>
                    </InfoButton>
                  </div>
                  <CardDescription>Shown on {serviceLabel(service.serviceType)} accounts and the people who own them</CardDescription>
                </div>
              </div>
            </CardHeader>
            <CardContent>
              <div className="w-full min-w-0 rounded-lg border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Badge</TableHead>
                      <TableHead>Color</TableHead>
                      <TableHead className="text-right">Actions</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {service.badges.map((badge) => (
                      <TableRow key={badge.badge}>
                        <TableCell>
                          <div className="space-y-1">
                            <ServiceBadge badge={{ ...badge, service_type: service.serviceType, server_nickname: '' }} />
                            {badge.description && <p className="text-sm text-muted-foreground">{badge.description}</p>}
                          </div>
                        </TableCell>
                        <TableCell>
                          {badge.color ? (
                            <div className="flex items-center gap-2">
                              <span className="size-6 rounded-full border-2 border-border" style={{ backgroundColor: badge.color }} />
                              <span className="font-mono text-xs text-muted-foreground">{badge.color}</span>
                            </div>
                          ) : (
                            <span className="text-xs text-muted-foreground">Server color</span>
                          )}
                        </TableCell>
                        <TableCell className="text-right">
                          <Button
                            variant="ghost"
                            size="sm"
                            disabled={!catalog.canEdit}
                            onClick={() => navigate({ to: '/admin/settings/badges/$serviceType/$badge', params: { serviceType: service.serviceType, badge: badge.badge } })}
                          >
                            <FontAwesomeIcon icon={faPenToSquare} className="mr-1 size-3" />
                            Edit
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            </CardContent>
          </Card>
        ))
      )}
    </div>
  );
};

export default AdminSettingsBadgesPage;
