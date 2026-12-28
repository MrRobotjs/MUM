import { HOME_PATH, canOpenPage } from '@/router/routePaths'
import { appPaths } from '@/router/appLinks'
"use client"

import * as React from "react"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import {
  faChartLine,
  faHouse,
  faUsers,
  faTicket,
  faInbox,
  faTowerBroadcast,
  faChartPie,
  faClockRotateLeft,
  faCreditCard,
  faDesktop,
  faGear,
  faUserTag,
  faRotate,
  faCheck,
  faTriangleExclamation,
} from "@fortawesome/free-solid-svg-icons"
import { useLocation } from "@tanstack/react-router"

import { NavMain } from "@/components/layout/NavMain"
import { NavServers } from "@/components/layout/NavServers"
import { NavArrApps } from "@/components/layout/NavArrApps"
import { NavSettings } from "@/components/layout/NavSettings"
import { NavAccount } from "@/components/layout/NavAccount"
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar"
import { useAuth } from "@/contexts/AuthContext"
import { useAlerts } from "@/contexts/AlertContext"
import { syncAllUsers, userSyncNotices } from "@/lib/userSync"
import { useSyncStatus } from "@/hooks/useSyncStatus"
import { USER_TOTAL_KEY_PREFIX, useUserTotal } from "@/hooks/useUserTotal"
import { SidebarCount } from "@/components/layout/SidebarCount"
import { useRequestCounts } from "@/hooks/useRequestReview"
import { useOpenIssueCount } from "@/hooks/useIssues"
import { useArrApps } from "@/hooks/useArrApps"
import { useSubscriptionsFeature } from "@/hooks/usePlans"
import { useSWRConfig } from "swr"
import { useStreamingSummary } from "@/hooks/useStreamingSummary"
import { Badge } from "@/components/ui/badge"
import { useAppName } from "@/hooks/useAppName"
import { useDiscoverFeature } from "@/hooks/useDiscoverFeature"
import { NavDiscover } from "@/components/layout/NavDiscover"

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const { isAdministrator, hasPermission, hasAnyPermission } = useAuth()
  const appName = useAppName()
  const { discover } = useDiscoverFeature()
  const canSyncUsers = hasPermission('edit_media_servers')
  const canViewStreams = hasPermission('view_streams')
  const subscriptions = useSubscriptionsFeature()
  const { apps: arrApps } = useArrApps(hasPermission('view_arr_apps'))
  const { isMobile, setOpenMobile } = useSidebar()
  const { success, error } = useAlerts()
  const { syncStatus } = useSyncStatus({ enabled: canSyncUsers })
  // Count only fresh observations for the sidebar stream badge.
  const { summary: observationSummary } = useStreamingSummary('all', canViewStreams)
  const observedCount = observationSummary?.servers.some(s => s.freshness === 'fresh') ? observationSummary.fresh_current_observations : null
  const [isStartingSync, setIsStartingSync] = React.useState(false)
  const [showSyncComplete, setShowSyncComplete] = React.useState(false)
  const userTotal = useUserTotal({ enabled: hasPermission('view_users') })
  const waitingRequests = useRequestCounts(hasPermission('view_requests') && discover)?.pending
  // Issues shows for anyone who may report or read them; Review Issues holders see the open count.
  const issues = hasAnyPermission('view_issues', 'report_issues')
  const openIssues = useOpenIssueCount(hasPermission('review_issues'))
  // A finished user sync refreshes every sidebar user count.
  const { mutate } = useSWRConfig()
  const refreshUserTotals = React.useCallback(() => {
    void mutate((key) => typeof key === "string" && key.startsWith(USER_TOTAL_KEY_PREFIX))
  }, [mutate])
  const previousSyncingRef = React.useRef(syncStatus.is_syncing)
  const location = useLocation()

  const handleLogoClick = () => {
    if (isMobile) {
      setOpenMobile(false)
    }
  }

  const handleSyncUsers = async () => {
    if (isStartingSync || syncStatus.is_syncing) return

    setIsStartingSync(true)
    try {
      // The request returns once the sync has finished, with its results.
      const { results, summary } = await syncAllUsers()
      for (const notice of userSyncNotices(results, summary)) {
        (notice.ok ? success : error)(notice.text)
      }
      refreshUserTotals()
    } catch (err: any) {
      if (err.status === 409) {
        error(err.message || 'A sync is already in progress')
      } else {
        error('Failed to sync users')
      }
    } finally {
      setIsStartingSync(false)
    }
  }

  React.useEffect(() => {
    if (syncStatus.is_syncing) {
      setIsStartingSync(false)
    }
  }, [syncStatus.is_syncing])


  React.useEffect(() => {
    const wasSyncing = previousSyncingRef.current
    const isSyncingNow = syncStatus.is_syncing

    previousSyncingRef.current = isSyncingNow

    if (!isSyncingNow && wasSyncing) {
      refreshUserTotals()
      setShowSyncComplete(true)
      const timeout = window.setTimeout(() => setShowSyncComplete(false), 3000)
      return () => window.clearTimeout(timeout)
    }

    if (isSyncingNow) {
      setShowSyncComplete(false)
    }
  }, [syncStatus.is_syncing, refreshUserTotals])

  React.useEffect(() => {
    if (!isStartingSync) {
      return
    }

    const timeout = window.setTimeout(() => {
      setIsStartingSync(false)
    }, 6000)

    return () => {
      window.clearTimeout(timeout)
    }
  }, [isStartingSync])

  const syncInProgress = syncStatus.is_syncing || isStartingSync

  // How a user sync goes, for whoever may start one.
  const syncStatusIndicator = canSyncUsers
    ? (
        syncInProgress ? (
          <FontAwesomeIcon icon={faRotate} className="size-4 text-primary animate-spin" />
        ) : showSyncComplete ? (
          <FontAwesomeIcon icon={faCheck} className="size-4 text-emerald-500" />
        ) : null
      )
    : null

  const streamBadgeIndicator = canViewStreams && observedCount !== null && BigInt(observedCount) > 0n
    ? (
        <Badge variant="default" className="h-5 min-w-5 px-1.5 text-[10px] font-semibold" title="Fresh activity observations across monitored servers">
          {observedCount}
        </Badge>
      )
    : null

  // Helper function to check if a nav item is active
  const isNavItemActive = (url: string) => {
    // Exact match for most pages
    if (location.pathname === url) return true

    // For Users page, also match user detail pages
    if (url === '/admin/users' && location.pathname.startsWith('/admin/users/')) return true

    // For Issues, also match an issue and the new-issue page
    if (url === appPaths.issues && location.pathname.startsWith(`${appPaths.issues}/`)) return true

    // For Subscriptions, also match its plans
    if (url === appPaths.subscriptions && location.pathname.startsWith(`${appPaths.subscriptions}/`)) return true

    // For Servers page, also match server pages, including their library and media pages
    if (url === '/admin/servers' && location.pathname.startsWith('/admin/servers/')) return true

    return false
  }

  // Settings has its own sidebar; every other page, server pages included,
  // shows the full navigation (the server being viewed opens in the list).
  const isSettingsRoute = location.pathname.startsWith('/admin/settings')
  const isAccountRoute = location.pathname === '/account' || location.pathname === '/account/'
  const isFocusedRoute = isSettingsRoute || isAccountRoute

  // Home sits above the Admin category on every sidebar; Discover only on
  // the full navigation, not the Settings and Account sidebars.
  const homeItems = [
    { title: 'Home', url: HOME_PATH, icon: faHouse, isActive: isNavItemActive(HOME_PATH) },
    ...(issues && !isFocusedRoute ? [{
      title: 'Issues',
      url: appPaths.issues,
      icon: faTriangleExclamation,
      isActive: isNavItemActive(appPaths.issues),
      count: openIssues ? <SidebarCount value={openIssues} singular="open issue" plural="open issues" /> : null,
    }] : []),
    ...(discover && !isFocusedRoute ? [{
      title: 'Requests',
      url: appPaths.requests,
      icon: faInbox,
      isActive: isNavItemActive(appPaths.requests),
      count: waitingRequests ? <SidebarCount value={waitingRequests} singular="pending request" plural="pending requests" /> : null,
    }] : []),
  ]

  const dashboardItem = {
    title: 'Dashboard',
    url: '/admin/dashboard',
    icon: faChartLine,
    isActive: isNavItemActive('/admin/dashboard'),
  }
  const usersItem = {
    title: 'Users',
    url: '/admin/users',
    icon: faUsers,
    isActive: isNavItemActive('/admin/users'),
    actions: canSyncUsers ? [
      {
        label: 'Sync Users',
        icon: faRotate,
        iconClassName: syncInProgress ? 'animate-spin text-primary' : undefined,
        onClick: handleSyncUsers,
        disabled: syncInProgress,
      }
    ] : undefined,
    count: userTotal !== null ? <SidebarCount value={userTotal} singular="user" plural="users" /> : null,
    statusIndicator: syncStatusIndicator,
  }
  const invitesItem = {
    title: 'Invites',
    url: '/admin/invites',
    icon: faTicket,
    isActive: isNavItemActive('/admin/invites'),
  }
  const subscriptionsItem = {
    title: 'Subscriptions',
    url: appPaths.subscriptions,
    icon: faCreditCard,
    isActive: isNavItemActive(appPaths.subscriptions),
  }
  const streamingItem = {
    title: 'Streaming',
    url: '/admin/streaming',
    icon: faTowerBroadcast,
    isActive: isNavItemActive('/admin/streaming'),
    statusIndicator: streamBadgeIndicator,
  }
  const historyItems = [
    {
      title: 'History',
      url: '/admin/history',
      icon: faClockRotateLeft,
      isActive: isNavItemActive('/admin/history'),
    },
    {
      title: 'Graphs',
      url: '/admin/graphs',
      icon: faChartPie,
      isActive: isNavItemActive('/admin/graphs'),
    },
  ]
  // Every Admin page in the sidebar, in order.
  const adminItems = [
    dashboardItem,
    usersItem,
    invitesItem,
    ...(subscriptions ? [subscriptionsItem] : []),
    streamingItem,
    ...historyItems,
  ]
  // Others see the pages their roles open.
  const canSeeDashboard = canOpenPage('/admin/dashboard', hasPermission)
  const heldItems = [
    ...(canSeeDashboard ? [dashboardItem] : []),
    ...(hasPermission('view_users') ? [usersItem] : []),
    ...(hasPermission('view_invites') ? [invitesItem] : []),
    ...(subscriptions && hasPermission('view_subscriptions') ? [subscriptionsItem] : []),
    ...(canViewStreams ? [streamingItem] : []),
    ...(hasPermission('view_history') ? historyItems : []),
    ...(hasPermission('view_roles') ? [{ title: 'Roles', url: '/admin/settings/roles', icon: faUserTag, isActive: false }] : []),
    ...(canOpenPage('/admin/settings', hasPermission) ? [{ title: 'Settings', url: '/admin/settings', icon: faGear, isActive: false }] : []),
  ]
  const navMainItems = isFocusedRoute ? (canSeeDashboard ? [dashboardItem] : []) : isAdministrator ? adminItems : heldItems

  return (
    <Sidebar collapsible="icon" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton asChild size="lg">
              <a href={HOME_PATH} onClick={handleLogoClick}>
                <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
                  <FontAwesomeIcon icon={faDesktop} className="size-4" />
                </div>
                <span className="truncate text-base font-semibold">{appName}</span>
              </a>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        {homeItems.length > 0 && <NavMain items={homeItems}>{isFocusedRoute || !discover ? null : <NavDiscover />}</NavMain>}
        {navMainItems.length > 0 && !isAccountRoute && <NavMain items={navMainItems} label="Admin" />}
        {hasAnyPermission('view_media_servers', 'view_libraries', 'view_history') && !isFocusedRoute ? <NavServers /> : null}
        {!isFocusedRoute && arrApps.length > 0 ? <NavArrApps apps={arrApps} /> : null}
        {isSettingsRoute ? <NavSettings /> : null}
        {isAccountRoute ? <NavAccount /> : null}
      </SidebarContent>
    </Sidebar>
  )
}
