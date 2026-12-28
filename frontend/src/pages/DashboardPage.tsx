import { DashboardLayout, ActivityCard, AdminLogCard, InvitesSummaryCard, ServerStatusCard, ArrAppsCard } from '../components/dashboard';
import { useAuth } from '../contexts/AuthContext';
import { cn } from '../lib/utils';

/** The dashboard, with the cards this account may see. */
export const DashboardPage = () => {
  const { hasPermission } = useAuth();
  const invites = hasPermission('view_invites');
  return (
    <DashboardLayout>
      <div className="space-y-6">
        {hasPermission('view_media_servers') && <ServerStatusCard />}
        {hasPermission('view_arr_apps') && <ArrAppsCard />}
        {hasPermission('view_history') && <ActivityCard />}
        <div className={cn('grid gap-6', invites && 'md:grid-cols-2')}>
          {invites && <InvitesSummaryCard />}
          <AdminLogCard />
        </div>
      </div>
    </DashboardLayout>
  );
};

export default DashboardPage;
