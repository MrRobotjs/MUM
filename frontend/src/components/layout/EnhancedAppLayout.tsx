import { HOME_PATH } from '@/router/routePaths';
import { AdminAccessWaitingBanner } from './AdminAccessWaitingBanner';
import { generateBreadcrumbs, openBreadcrumbs } from './breadcrumbs';
import { useCurrentBreadcrumbNames } from '@/hooks/useBreadcrumbNames';
import { ReactNode, useEffect, useRef, useState } from 'react';
import { useLocation, Link } from '@tanstack/react-router';
import { AppSidebar } from './AppSidebar';
import { ModeToggle } from './ModeToggle';
import { DeviceNotificationPrompt } from './DeviceNotificationPrompt';
import { WaitingSignIns } from './WaitingSignIns';
import { NotificationsDrawer } from './NotificationsDrawer';
import { ActivityDropdown } from './ActivityDropdown';
import { NavUser } from './NavUser';
import { useAccountAvatar } from '../../hooks/useAccountAvatar';
import { useAuth } from '../../contexts/AuthContext';
import { useAppName } from '@/hooks/useAppName';
import { useIsMobile } from '@/hooks/use-mobile';
import { SidebarInset, SidebarProvider, SidebarTrigger } from '@/components/ui/sidebar';
import { Separator } from '@/components/ui/separator';
import {
  Breadcrumb,
  BreadcrumbList,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/ui/breadcrumb';

// Home, Admin and Account Settings each mount their own layout; the sidebar
// keeps its collapsed or open state in a cookie so moving between them, or
// reloading, doesn't open it again.
const savedSidebarOpen = () => typeof document === 'undefined' || !document.cookie.split('; ').includes('sidebar_state=false');

type EnhancedAppLayoutProps = {
  children: ReactNode;
  showSidebar?: boolean;
};

export const EnhancedAppLayout = ({
  children,
  showSidebar = true,
}: EnhancedAppLayoutProps) => {
  const { hasPermission, hasAnyPermission, user } = useAuth();
  const { current: avatar } = useAccountAvatar();
  const location = useLocation();
  const isMobile = useIsMobile();
  const [showMobileHeader, setShowMobileHeader] = useState(true);
  const lastScrollY = useRef(0);

  const appName = useAppName();
  const breadcrumbs = openBreadcrumbs(generateBreadcrumbs(location.pathname, useCurrentBreadcrumbNames()), hasPermission);

  useEffect(() => {
    if (!showSidebar || !isMobile) {
      setShowMobileHeader(true);
      return;
    }

    const handleScroll = () => {
      const currentScrollY = window.scrollY || 0;
      const delta = currentScrollY - lastScrollY.current;
      const threshold = 6;

      if (Math.abs(delta) < threshold) return;

      if (currentScrollY <= 0) {
        setShowMobileHeader(true);
      } else if (delta > 0) {
        setShowMobileHeader(false);
      } else {
        setShowMobileHeader(true);
      }

      lastScrollY.current = currentScrollY;
    };

    lastScrollY.current = window.scrollY || 0;
    window.addEventListener('scroll', handleScroll, { passive: true });
    return () => window.removeEventListener('scroll', handleScroll);
  }, [isMobile, showSidebar]);

  if (!showSidebar) {
    // Simple layout without sidebar (for login, public pages, etc.)
    return (
      <div className="flex min-h-screen flex-col">
        <header className="border-b border bg-surface shadow-sm">
          <nav className="flex h-16 items-center justify-between px-4">
            <div className="flex items-center gap-2">
              <span className="mask mask-squircle bg-primary/20 px-3 py-2 text-sm font-semibold uppercase tracking-wide text-primary">
                MUM
              </span>
              <span className="text-sm font-medium text-foreground/80">{appName}</span>
            </div>
            <ModeToggle />
          </nav>
        </header>

        <main className="mx-auto w-full max-w-7xl grow px-4 py-8 sm:px-6 lg:px-8">
          {children}
        </main>

        <footer className="footer footer-center bg-muted p-4 text-foreground">
          <div>
            <p>
              © {new Date().getFullYear()} {appName}
            </p>
          </div>
        </footer>
      </div>
    );
  }

  // Layout with Shadcn sidebar
  return (
    <SidebarProvider
      defaultOpen={savedSidebarOpen()}
      style={
        {
          "--sidebar-width": "14rem",
          "--header-height": "4rem",
        } as React.CSSProperties
      }
    >
      <AppSidebar variant="inset" collapsible="icon" />
      <SidebarInset>
        {/* Header/Navbar */}
        <header
          className={`flex h-(--header-height) shrink-0 items-center gap-2 border-b transition-[width,height] duration-300 ease-linear group-has-data-[collapsible=icon]/sidebar-wrapper:h-(--header-height) ${
            isMobile
              ? `sticky top-0 z-30 bg-surface/95 backdrop-blur transition-transform duration-250 ease-out will-change-transform ${
                  showMobileHeader ? 'translate-y-0' : '-translate-y-full'
                }`
              : ''
          }`}
        >
          <div className="flex w-full items-center gap-1 px-4 lg:gap-2 lg:px-6">
            <SidebarTrigger className="-ml-1" />
            <Separator orientation="vertical" className="mx-2 data-[orientation=vertical]:h-4" />
            <Breadcrumb className="min-w-0 flex-1 overflow-hidden">
              <BreadcrumbList className="flex-nowrap">
                <BreadcrumbItem className="hidden shrink-0 md:block">
                  <BreadcrumbLink asChild>
                    <Link to={HOME_PATH} className="max-w-50 truncate">{appName}</Link>
                  </BreadcrumbLink>
                </BreadcrumbItem>
                {breadcrumbs.map((crumb, index) => {
                  const isLast = index === breadcrumbs.length - 1
                  const isPenultimate = index === breadcrumbs.length - 2
                  const showMobile = isLast || isPenultimate

                  return (
                    <span key={`${index}:${crumb.href}`} className="contents">
                      <BreadcrumbSeparator
                        className={
                          index === 0 || !isLast ? "hidden shrink-0 md:block" : "shrink-0"
                        }
                      />
                      <BreadcrumbItem
                        className={
                          isLast ? "min-w-0" : showMobile ? "min-w-0 max-md:max-w-1/2 max-md:shrink-0" : "hidden min-w-0 md:inline-flex"
                        }
                      >
                        {isLast ? (
                          <BreadcrumbPage className="truncate">{crumb.label}</BreadcrumbPage>
                        ) : (
                          <BreadcrumbLink asChild>
                            <Link to={crumb.href} search={crumb.search} className="truncate">{crumb.label}</Link>
                          </BreadcrumbLink>
                        )}
                      </BreadcrumbItem>
                    </span>
                  )
                })}
              </BreadcrumbList>
            </Breadcrumb>
            <div className="ml-auto flex shrink-0 items-center gap-2">
              {hasAnyPermission('edit_media_servers', 'sync_libraries', 'system_settings') && <ActivityDropdown />}
              <NotificationsDrawer />
              <NavUser user={{ name: user?.display_name || user?.username || 'User', avatar }} />
            </div>
          </div>
        </header>

        {/* Main content */}
        <main className="flex min-w-0 flex-1 flex-col px-4 py-6 lg:px-8">
          <div className="mx-auto w-full min-w-0 max-w-7xl"><AdminAccessWaitingBanner />{children}</div>
          <DeviceNotificationPrompt />
          <WaitingSignIns />
        </main>
      </SidebarInset>
    </SidebarProvider>
  );
};
