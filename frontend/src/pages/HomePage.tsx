import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { EditMessage, HomeMessageCard } from '../components/home/HomeMessage';
import { HomeNotices } from '../components/home/HomeNotices';
import { RecentlyAdded } from '../components/home/RecentlyAdded';
import { RecentlyWatched } from '../components/home/RecentlyWatched';
import { RecentRequests } from '../components/home/RecentRequests';
import { seeAllClass } from '../components/home/HomeSection';
import { WatchingNow } from '../components/home/WatchingNow';
import { YourIssues } from '../components/home/YourIssues';
import { YourMembership } from '../components/home/YourMembership';
import { YourServers } from '../components/home/YourServers';
import { useAuth } from '../contexts/AuthContext';
import { useDiscoverFeature } from '../hooks/useDiscoverFeature';
import { useHome } from '../hooks/useHome';
import { useOwnSubscription } from '../hooks/useOwnSubscription';
import { useSubscriptionsFeature } from '../hooks/usePlans';
import { appLinks } from '../router/appLinks';

/** Everyone's own page after signing in, administrators included: only what is theirs, and only the parts that apply. */
export const HomePage = () => {
  const { user, hasPermission, hasAnyPermission } = useAuth();
  const canEditMessage = hasPermission('general_settings');
  const { discover } = useDiscoverFeature();
  const { data: subscription, mutate } = useOwnSubscription(useSubscriptionsFeature());
  const { home, error, loading, retry, streams, colors } = useHome();
  const name = user?.display_name || user?.username || '';
  const member = subscription?.member ?? null;
  return (
    <div className="space-y-8">
      <PageHeader title={name ? `Welcome ${name}` : 'Welcome'} actions={canEditMessage && home && !home.message ? <EditMessage message={null} onSaved={retry} /> : undefined} />
      {home?.message ? <HomeMessageCard message={home.message} edit={canEditMessage ? <EditMessage message={home.message} onSaved={retry} /> : undefined} /> : null}
      {home ? <HomeNotices home={home} member={member} refresh={mutate} /> : null}
      {error && !home ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} />
          <AlertTitle>Failed to load your page</AlertTitle>
          <AlertDescription>{error.message}<Button variant="outline" size="sm" className="mt-2" onClick={retry}>Retry</Button></AlertDescription>
        </Alert>
      ) : null}
      <WatchingNow streams={streams} colors={colors} />
      {member ? <YourMembership member={member} /> : null}
      {home ? <YourServers servers={home.servers} /> : loading ? <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">{[0, 1].map((i) => <Skeleton key={i} className="h-24 w-full rounded-xl" />)}</div> : null}
      <div className="grid gap-8 empty:hidden xl:gap-6 xl:has-[>:nth-child(2)]:grid-cols-2">
        {discover ? <RecentRequests /> : null}
        {hasAnyPermission('view_issues', 'report_issues') ? <YourIssues /> : null}
      </div>
      {home ? <RecentlyAdded titles={home.recently_added} /> : null}
      {home ? <RecentlyWatched plays={home.recent_plays} more={hasPermission('view_users') && hasPermission('view_history') && user ? <Link {...appLinks.userHistory(user.uuid)} className={seeAllClass}>See all</Link> : undefined} /> : null}
    </div>
  );
};

export default HomePage;
