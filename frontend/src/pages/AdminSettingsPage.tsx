import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faGear,
  faUsers,
  faUserGroup,
  faShield,
  faTags,
  faServer,
  faClockRotateLeft, faHardDrive, faBook,
  faCode,
  faChevronRight,
  faCircleInfo,
  faNetworkWired,
  faBoxArchive,
  faPlug,
  faBell,
  faCompass,
  faCloudArrowDown,
  faCreditCard,
} from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { Card, CardDescription, CardHeader, CardTitle } from '../components/ui/card';
import { Badge } from '../components/ui/badge';
import { usePeopleReview } from '../components/users/PeopleReview';
import { useAuth } from '../contexts/AuthContext';
import { appPaths } from '../router/appLinks';
import { canOpenPage } from '../router/routePaths';

interface SettingsCategoryProps {
  title: string;
  description: string;
  icon: React.ReactNode;
  href: string;
  /** How many things wait for a decision there. */
  count?: number;
  /** Opens in a new tab: the page has no sidebar to come back with. */
  newTab?: boolean;
}

const SettingsCategory = ({ title, description, icon, href, count, newTab }: SettingsCategoryProps) => {
  const { hasPermission } = useAuth();
  if (!canOpenPage(href, hasPermission)) return null;
  return (
    <Link to={href} className="block" {...(newTab ? { target: '_blank', rel: 'noopener noreferrer' } : {})}>
      <Card className="group cursor-pointer transition-all hover:border-primary hover:shadow-md">
        <CardHeader>
          <div className="flex items-start justify-between">
            <div className="flex items-center gap-3">
              <div className="flex size-12 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary transition-colors group-hover:bg-primary group-hover:text-primary-foreground">
                {icon}
              </div>
              <div>
                <CardTitle className="text-lg font-semibold transition-colors group-hover:text-primary">
                  {title}
                  {count ? <Badge className="ml-2" title={`${count} to review`}>{count}</Badge> : null}
                </CardTitle>
                <CardDescription className="mt-1 text-sm">
                  {description}
                </CardDescription>
              </div>
            </div>
            <FontAwesomeIcon icon={faChevronRight} className="size-5 text-muted-foreground transition-transform group-hover:translate-x-1 group-hover:text-primary" />
          </div>
        </CardHeader>
      </Card>
    </Link>
  );
};

export const AdminSettingsPage = () => {
  const waiting = usePeopleReview().total;
  return (
    <div className="space-y-6">
      <PageHeader
        title="Settings"
        description="Configure and manage your MUM installation"
      />

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {/* General Settings */}
        <SettingsCategory
          title="General"
          description="Set the application name"
          icon={<FontAwesomeIcon icon={faGear} className="size-6" />}
          href="/admin/settings/general"
        />

        {/* People */}
        <SettingsCategory
          title="People"
          description="Everyone with a MUM account, and the servers they use"
          icon={<FontAwesomeIcon icon={faUserGroup} className="size-6" />}
          href={appPaths.people}
          count={waiting}
        />

        {/* Roles */}
        <SettingsCategory
          title="Roles"
          description="One ranked list of roles for everyone, with their permissions"
          icon={<FontAwesomeIcon icon={faShield} className="size-6" />}
          href="/admin/settings/roles"
        />

        {/* Badges */}
        <SettingsCategory
          title="Badges"
          description="How the badges your servers report look"
          icon={<FontAwesomeIcon icon={faTags} className="size-6" />}
          href="/admin/settings/badges"
        />

        {/* User Settings */}
        <SettingsCategory
          title="User Settings"
          description="Set how people sign in, how long they stay signed in, and profiles"
          icon={<FontAwesomeIcon icon={faUsers} className="size-6" />}
          href="/admin/settings/users/general"
        />

        {/* Media Servers */}
        <SettingsCategory
          title="Media Servers"
          description="Connect and configure media servers (Plex, Jellyfin, Emby, etc.)"
          icon={<FontAwesomeIcon icon={faServer} className="size-6" />}
          href="/admin/settings/media-servers"
        />

        {/* Arr Apps */}
        <SettingsCategory
          title="Arr Apps"
          description="Connect your Arr apps, and set up Keep searching and Stuck downloads"
          icon={<FontAwesomeIcon icon={faCloudArrowDown} className="size-6" />}
          href={appPaths.arrAppsSettings}
        />

        {/* Integrations */}
        <SettingsCategory
          title="Integrations"
          description="Connect services such as Discord, for sign-in, invitations and a bot"
          icon={<FontAwesomeIcon icon={faPlug} className="size-6" />}
          href="/admin/settings/integrations"
        />

        {/* Discover */}
        <SettingsCategory
          title="Discover"
          description="Let people browse movies, shows and music, and choose the Arr apps requests go to"
          icon={<FontAwesomeIcon icon={faCompass} className="size-6" />}
          href="/admin/settings/discover"
        />

        {/* Subscriptions */}
        <SettingsCategory
          title="Subscriptions"
          description="Prepare plans with the servers, libraries and requests people can have"
          icon={<FontAwesomeIcon icon={faCreditCard} className="size-6" />}
          href={appPaths.subscriptionSettings}
        />

        {/* Destinations */}
        <SettingsCategory
          title="Destinations"
          description="Choose where MUM sends event notifications"
          icon={<FontAwesomeIcon icon={faBell} className="size-6" />}
          href={appPaths.destinations}
        />

        {/* System, in the sidebar's order */}
        <SettingsCategory
          title="Info"
          description="View runtime information, the log level and live updates"
          icon={<FontAwesomeIcon icon={faCircleInfo} className="size-6" />}
          href="/admin/settings/info"
        />
        <SettingsCategory
          title="Network"
          description="Set how MUM is reached, and which proxies and websites it trusts"
          icon={<FontAwesomeIcon icon={faNetworkWired} className="size-6" />}
          href="/admin/settings/network"
        />
        <SettingsCategory
          title="Backups"
          description="Copies of everything in MUM, and restoring one"
          icon={<FontAwesomeIcon icon={faBoxArchive} className="size-6" />}
          href="/admin/settings/backups"
        />
        <SettingsCategory
          title="Jobs"
          description="Refresh each server&apos;s users and libraries"
          icon={<FontAwesomeIcon icon={faClockRotateLeft} className="size-6" />}
          href="/admin/settings/jobs"
        />
        <SettingsCategory
          title="Cache"
          description="Images kept on disk for each server"
          icon={<FontAwesomeIcon icon={faHardDrive} className="size-6" />}
          href="/admin/settings/cache"
        />
        <SettingsCategory
          title="API Docs"
          description="Everything MUM&apos;s API offers, with examples"
          icon={<FontAwesomeIcon icon={faBook} className="size-6" />}
          href="/admin/api-docs"
          newTab
        />
        <SettingsCategory
          title="API Debug"
          description="Record what media servers send MUM, for troubleshooting"
          icon={<FontAwesomeIcon icon={faCode} className="size-6" />}
          href="/admin/settings/api-debug"
        />
      </div>
    </div>
  );
};

export default AdminSettingsPage;
