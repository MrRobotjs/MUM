import { appPaths } from '../router/appLinks';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faChevronRight, faTags, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { PageLink } from '../components/common/PageLink';
import { ServiceBadge, badgeTintClasses, badgeTintVariables } from '@/components/common/Badge';
import { cn } from '@/lib/utils';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Spinner } from '@/components/ui/spinner';
import { getServiceIcon, getServicePalette } from '@/config/mediaServiceMetadata';
import { serverColorStyle } from '../lib/serverColor';
import { badgeFilterValue, type ServerBadges } from '../lib/serviceBadges';
import { useBadgeCatalog, serviceLabel } from '../hooks/useBadgeCatalog';

const plural = (count: number) => `${count} account${count === 1 ? '' : 's'}`;

// One server: the badges it can report, what each means and how many of its
// accounts have it. A count opens Users filtered to that badge on this server.
const ServerBadgesCard = ({ server }: { server: ServerBadges }) => (
  <Card style={serverColorStyle(server.serviceType, server.color)}>
    <CardHeader>
      <div className="flex items-center gap-3">
        <div
          className={cn('flex size-10 shrink-0 items-center justify-center rounded-full border', badgeTintClasses)}
          style={{ ...badgeTintVariables(getServicePalette(server.serviceType).avatar), backgroundColor: 'var(--badge-bg)', borderColor: 'var(--badge-border)', color: 'var(--badge-text)' }}
        >
          {getServiceIcon(server.serviceType, 'size-5')}
        </div>
        <div className="min-w-0">
          <CardTitle className="truncate text-xl font-semibold">{server.serverNickname}</CardTitle>
          <CardDescription>{serviceLabel(server.serviceType)}</CardDescription>
        </div>
      </div>
    </CardHeader>
    <CardContent>
      {server.badges.length === 0 ? (
        <p className="text-sm text-muted-foreground">This server doesn't report any badges.</p>
      ) : (
        <ul className="divide-y rounded-lg border">
          {server.badges.map((badge) => (
            <li key={badge.badge} className="flex items-center gap-3 p-3">
              <div className="min-w-0 flex-1 space-y-1">
                <ServiceBadge badge={{ ...badge, color: server.color, service_type: server.serviceType, server_nickname: server.serverNickname }} />
                <p className="text-sm text-muted-foreground">{badge.description}</p>
              </div>
              {badge.count > 0 ? (
                <PageLink
                  to={appPaths.people}
                  search={{ badge: badgeFilterValue(server.serviceType, badge.badge), server: String(server.serverId) }}
                  className="inline-flex shrink-0 items-center gap-2 rounded-md px-2 py-1 text-sm font-medium hover:bg-accent"
                  title={`Show the ${plural(badge.count)} on ${server.serverNickname} with this badge`}
                >
                  {badge.count}
                  <FontAwesomeIcon icon={faChevronRight} className="size-3 text-muted-foreground" />
                </PageLink>
              ) : (
                <span className="shrink-0 px-2 text-sm text-muted-foreground" title="No accounts have this badge">0</span>
              )}
            </li>
          ))}
        </ul>
      )}
    </CardContent>
  </Card>
);

// Badges are what each server reports about its accounts. Their looks are
// fixed and take the server's colour; who has one is decided by server sync,
// never by hand.
export const AdminSettingsBadgesPage = () => {
  const { data: catalog, error, isLoading } = useBadgeCatalog();

  return (
    <div className="space-y-6">
      <PageHeader
        title="Badges"
        description="What each server reports about its accounts, updated on every user sync. Badges take the server's colour, which you can change on Media Servers."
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
      ) : catalog && catalog.servers.length === 0 ? (
        <Card>
          <CardContent className="py-8 text-center text-muted-foreground">
            <FontAwesomeIcon icon={faTags} className="mb-2 text-2xl text-muted-foreground/30" />
            <p className="text-sm">Add a media server to see its badges.</p>
          </CardContent>
        </Card>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {catalog?.servers.map((server) => <ServerBadgesCard key={server.serverId} server={server} />)}
        </div>
      )}
    </div>
  );
};

export default AdminSettingsBadgesPage;
