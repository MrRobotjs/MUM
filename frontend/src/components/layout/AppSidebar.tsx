import { HOME_PATH } from '@/router/routePaths'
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
  faDesktop,
  faRotate,
  faCheck,
  faTriangleExclamation,
  faGaugeHigh,
} from "@fortawesome/free-solid-svg-icons"
import { useLocation } from "@tanstack/react-router"

import { NavMain } from "@/components/layout/NavMain"
import { NavServers } from "@/components/layout/NavServers"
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
import { useWaitingRequestCount } from "@/hooks/useRequestReview"
import { useOpenIssueCount } from "@/hooks/useIssues"
import { useStuckDownloads } from "@/hooks/useStuckDownloads"
import { stuckAttentionCount } from "@/lib/stuckDownloads"
import { useArrApps } from "@/hooks/useArrApps"
import { arrAppSlug } from "@/lib/arrApps"
import { ArrMark } from "@/components/arrApps/ArrMark"
import { useSWRConfig } from "swr"
import { useStreamingSummary } from "@/hooks/useStreamingSummary"
import { Badge } from "@/components/ui/badge"
import { useDiscoverFeature } from "@/hooks/useDiscoverFeature"
import { NavDiscover } from "@/components/layout/NavDiscover"

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const { isAdministrator, hasAdminAccess, hasPermission, hasAnyPermission } = useAuth()
  const { discover } = useDiscoverFeature()
  const { apps: arrApps } = useArrApps(isAdministrator)
  const { stuck } = useStuckDownloads(isAdministrator && arrApps.length > 0)
  const { isMobile, setOpenMobile } = useSidebar()
  const { success, error } = useAlerts()
  const { syncStatus } = useSyncStatus({ enabled: hasAdminAccess })
  // Count only fresh observations for the sidebar stream badge.
  const { summary: observationSummary } = useStreamingSummary('all', isAdministrator)
  const observedCount = observationSummary?.servers.some(s => s.freshness === 'fresh') ? observationSummary.fresh_current_observations : null
  const [isStartingSync, setIsStartingSync] = React.useState(false)
  const [showSyncComplete, setShowSyncComplete] = React.useState(false)
  const userTotal = useUserTotal({ enabled: isAdministrator })
  const waitingRequests = useWaitingRequestCount(hasPermission('view_requests') && discover)
  // Issues shows for anyone who may report or read them; Manage Issues holders see the open count.
  const issues = hasAnyPermission('view_issues', 'report_issues')
  const openIssues = useOpenIssueCount(hasPermission('manage_issues'))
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

  // Only show sync indicator if user has admin access (can edit users)
  const syncStatusIndicator = isAdministrator
    ? (
        syncInProgress ? (
          <FontAwesomeIcon icon={faRotate} className="size-4 text-primary animate-spin" />
        ) : showSyncComplete ? (
          <FontAwesomeIcon icon={faCheck} className="size-4 text-emerald-500" />
        ) : null
      )
    : null

  const streamBadgeIndicator = isAdministrator && observedCount !== null && BigInt(observedCount) > 0n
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
  // Every Admin page in the sidebar, in order.
  const adminItems = [
    dashboardItem,
    {
      title: 'Users',
      url: '/admin/users',
      icon: faUsers,
      isActive: isNavItemActive('/admin/users'),
      actions: [
        {
          label: 'Sync Users',
          icon: faRotate,
          iconClassName: syncInProgress ? 'animate-spin text-primary' : undefined,
          onClick: handleSyncUsers,
          disabled: syncInProgress,
        }
      ],
      count: userTotal !== null ? <SidebarCount value={userTotal} singular="user" plural="users" /> : null,
      statusIndicator: syncStatusIndicator,
    },
    {
      title: 'Invites',
      url: '/admin/invites',
      icon: faTicket,
      isActive: isNavItemActive('/admin/invites'),
    },
    {
      title: 'Streaming',
      url: '/admin/streaming',
      icon: faTowerBroadcast,
      isActive: isNavItemActive('/admin/streaming'),
      statusIndicator: streamBadgeIndicator,
    },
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
  // Arr Apps: one link per Radarr or Sonarr app, with what needs attention on it.
  const arrAppItems = [...arrApps].sort((a, b) => a.name.localeCompare(b.name)).map((app) => {
    const url = `/admin/arr-apps/${arrAppSlug(arrApps, app)}`
    const count = stuckAttentionCount(stuck.filter((view) => view.app_id === app.id))
    return {
      title: app.name,
      url,
      iconNode: <ArrMark kind={app.kind} className="size-4" />,
      isActive: location.pathname === url,
      count: count ? <SidebarCount value={count} singular="download needs attention" plural="downloads need attention" /> : null,
    }
  })
  const overviewItem = { title: 'Overview', url: '/admin/arr-apps', icon: faGaugeHigh, isActive: location.pathname === '/admin/arr-apps' }
  const navMainItems = isAdministrator ? (isFocusedRoute ? [dashboardItem] : adminItems) : []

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
                <div className="grid flex-1 text-left text-sm leading-tight">
                  <span className="truncate font-semibold">Admin Dashboard</span>
                  <span className="truncate text-xs">Media User Manager</span>
                </div>
              </a>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        {homeItems.length > 0 && <NavMain items={homeItems}>{isFocusedRoute || !discover ? null : <NavDiscover />}</NavMain>}
        {(hasAdminAccess || navMainItems.length > 0) && !isAccountRoute && <NavMain items={navMainItems} label={navMainItems.length > 0 ? 'Admin' : undefined} />}
        {hasAdminAccess && !isFocusedRoute ? <NavServers /> : null}
        {isAdministrator && !isFocusedRoute && arrAppItems.length > 0 ? <NavMain items={[overviewItem, ...arrAppItems]} label="Arr Apps" /> : null}
        {hasAdminAccess && isSettingsRoute ? <NavSettings /> : null}
        {isAccountRoute ? <NavAccount /> : null}
      </SidebarContent>
    </Sidebar>
  )
}
