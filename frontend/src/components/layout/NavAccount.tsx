import { Link, useLocation } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faBell, faKey, faLink, faSliders, faUser } from '@fortawesome/free-solid-svg-icons';
import { SidebarGroup, SidebarGroupContent, SidebarGroupLabel, SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from '@/components/ui/sidebar';

const sections = [
  { tab: 'overview', label: 'Overview', icon: faUser },
  { tab: 'credentials', label: 'Credentials', icon: faKey },
  { tab: 'linked-accounts', label: 'Linked accounts', icon: faLink },
  { tab: 'preferences', label: 'Preferences', icon: faSliders },
  { tab: 'notifications', label: 'Notifications', icon: faBell },
] as const;

export function NavAccount() {
  const { isMobile, setOpenMobile } = useSidebar();
  const location = useLocation();
  const active = (location.search as { tab?: string }).tab ?? 'overview';
  return <SidebarGroup>
    <SidebarGroupLabel>Account Settings</SidebarGroupLabel>
    <SidebarGroupContent><SidebarMenu>
      {sections.map(section => <SidebarMenuItem key={section.tab}>
        <SidebarMenuButton asChild tooltip={section.label} isActive={active === section.tab}>
          <Link to="/account" search={{tab: section.tab}} onClick={() => { if (isMobile) setOpenMobile(false); }}>
            <FontAwesomeIcon icon={section.icon} className="h-4 w-4" /><span>{section.label}</span>
          </Link>
        </SidebarMenuButton>
      </SidebarMenuItem>)}
    </SidebarMenu></SidebarGroupContent>
  </SidebarGroup>;
}
