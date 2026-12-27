import { Link, useLocation } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faBell, faCreditCard, faKey, faLink, faSliders, faUser, faUserLock } from '@fortawesome/free-solid-svg-icons';
import { SidebarGroup, SidebarGroupContent, SidebarGroupLabel, SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from '@/components/ui/sidebar';
import { useSubscriptionsFeature } from '../../hooks/usePlans';
import { useProfilesFeature } from '../../hooks/useProfile';

const sections = [
  { tab: 'overview', label: 'Overview', icon: faUser },
  { tab: 'privacy', label: 'Privacy', icon: faUserLock },
  { tab: 'credentials', label: 'Credentials', icon: faKey },
  { tab: 'linked-accounts', label: 'Linked accounts', icon: faLink },
  { tab: 'subscription', label: 'Subscription', icon: faCreditCard },
  { tab: 'preferences', label: 'Preferences', icon: faSliders },
  { tab: 'notifications', label: 'Notifications', icon: faBell },
] as const;

export function NavAccount() {
  const { isMobile, setOpenMobile } = useSidebar();
  const subscriptions = useSubscriptionsFeature();
  const profiles = useProfilesFeature();
  const location = useLocation();
  const active = (location.search as { tab?: string }).tab ?? 'overview';
  return <SidebarGroup>
    <SidebarGroupLabel>Account Settings</SidebarGroupLabel>
    <SidebarGroupContent><SidebarMenu>
      {sections.filter(section => (section.tab !== 'subscription' || subscriptions) && (section.tab !== 'privacy' || profiles)).map(section => <SidebarMenuItem key={section.tab}>
        <SidebarMenuButton asChild tooltip={section.label} isActive={active === section.tab}>
          <Link to="/account" search={{tab: section.tab}} onClick={() => { if (isMobile) setOpenMobile(false); }}>
            <FontAwesomeIcon icon={section.icon} className="h-4 w-4" /><span>{section.label}</span>
          </Link>
        </SidebarMenuButton>
      </SidebarMenuItem>)}
    </SidebarMenu></SidebarGroupContent>
  </SidebarGroup>;
}
