import { Outlet } from '@tanstack/react-router';
import { EnhancedAppLayout } from '../components';
import { DiscoverGate } from '../components/discover/DiscoverOffPage';

/** The signed-in layout; discoverOnly pages show only while Discover is on. */
export const AppShell = ({ discoverOnly = false }: { discoverOnly?: boolean }) => {
  return (
    <EnhancedAppLayout showSidebar={true}>
      {discoverOnly ? <DiscoverGate><Outlet /></DiscoverGate> : <Outlet />}
    </EnhancedAppLayout>
  );
};

export default AppShell;
