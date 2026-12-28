import { SidebarIconRail, iconRailGroup, iconRailButton } from "@/components/layout/SidebarIconRail"
import { canOpenPage } from '../../router/routePaths';
import { appPaths, appLinks, serverRoutePath } from '../../router/appLinks';
import { serverNicknameSlug } from '../../lib/serverNickname';
import { useServerRoutes } from '../../lib/serverRoutes';
"use client"

import * as React from "react"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import {
  faChevronRight,
  faCircleInfo,
  faGear,
  faLayerGroup,
  faGaugeHigh,
  faHeartPulse,
  faChartPie,
  faClockRotateLeft,
  faRotate,
  faServer,
  faUsers,
} from "@fortawesome/free-solid-svg-icons"
import { Link, useLocation } from "@tanstack/react-router"

import { useServerOptions } from "@/hooks/useServerOptions"
import { useServerLibraries } from "@/hooks/useServerLibraries"
import { useUserTotal } from "@/hooks/useUserTotal"
import { useServerUsername } from "@/hooks/useServerUsername"
import { serverUserNav } from "@/lib/serverUserNav"
import { SidebarCount } from "@/components/layout/SidebarCount"
import { useSyncServerLibraries } from "@/hooks/useSyncServerLibraries"
import { getServiceIcon } from "@/config/mediaServiceMetadata"
import { serverColorStyle } from "@/lib/serverColor"
import { ACTIVITY_GRAPH_SERVICES } from "@/pages/GraphsPage"
import { libraryTypeIcon } from "@/components/servers/ServerLibrariesCard"
import { useAlerts } from "@/contexts/AlertContext"
import { useAuth } from "@/contexts/AuthContext"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
import { Skeleton } from "@/components/ui/skeleton"
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar"

type ServerNavItemProps = {
  server: {
    id: number
    server_nickname: string
    color?: string
    service_type: string
  }
  pathname: string
  onNavigate: () => void
  userId?: string
}

// Server types with play history: recorded by MUM or imported from the server.
export const HISTORY_SERVICES = new Set(["plex", "jellyfin", "emby", "audiobookshelf", "tofa"])
const LIBRARY_SERVICES = new Set(["plex", "jellyfin", "emby", "kavita", "audiobookshelf", "komga", "romm", "tofa"])

// A server's own pages, in sidebar order. Resources (the server's dashboard
// graphs) is offered for Plex and Tofa servers; every server has Uptime.
const serverPages = [
  { title: "Overview", suffix: "", to: appPaths.server, icon: faCircleInfo, types: null },
  { title: "Users", suffix: "/users", to: appPaths.serverUsers, icon: faUsers, types: null },
  { title: "Libraries", suffix: "/libraries", to: appPaths.serverLibraries, icon: faLayerGroup, types: LIBRARY_SERVICES },
  { title: "History", suffix: "/history", to: appPaths.serverHistory, icon: faClockRotateLeft, types: HISTORY_SERVICES },
  { title: "Graphs", suffix: "/graphs", to: appPaths.serverGraphs, icon: faChartPie, types: ACTIVITY_GRAPH_SERVICES },
  { title: "Resources", suffix: "/resources", to: appPaths.serverResources, icon: faGaugeHigh, types: new Set(["plex", "tofa"]) },
  { title: "Uptime", suffix: "/uptime", to: appPaths.serverUptime, icon: faHeartPulse, types: null },
] as const

/** The pages a server of this type has, in sidebar order; with hasPermission, only those the person can open. */
export function serverPagesFor(serviceType: string, hasPermission?: (permission: string) => boolean) {
  return serverPages.filter((page) => (page.types === null || page.types.has(serviceType)) && (!hasPermission || canOpenPage(page.to, hasPermission)))
}

const ServerNavItem = ({ server, pathname, onNavigate, userId }: ServerNavItemProps) => {
  const routes = useServerRoutes()
  const { success, error } = useAlerts()
  const { hasPermission } = useAuth()
  const canViewServer = hasPermission("view_media_servers")
  const canViewLibraries = hasPermission("view_libraries")
  const pages = serverPagesFor(server.service_type, hasPermission)
  const [librariesRequested, setLibrariesRequested] = React.useState(false)
  const { libraries, loading, error: librariesError, refresh, hasLoaded } =
    useServerLibraries(server.id, { enabled: librariesRequested && canViewLibraries })
  const { sync, isSyncing } = useSyncServerLibraries(server.id, {
    onSuccess: () => success("Library sync started"),
    onError: (message) => error(message),
  })

  const serverSlug = `${server.service_type}/${serverNicknameSlug(server.server_nickname)}`
  const serviceId = server.service_type
  const serviceIcon =
    getServiceIcon(server.service_type, "h-4 w-4") ?? (
      <FontAwesomeIcon icon={faServer} className="h-4 w-4" />
    )

  const isLibraryActive = (libraryId: number) => {
    const libraryPath = serverRoutePath(appPaths.library, serverSlug).replace("$libraryId", String(libraryId))
    return pathname === libraryPath || pathname.startsWith(`${libraryPath}/`)
  }

  const requestLibraries = React.useCallback(() => {
    setLibrariesRequested(true)
  }, [])

  // The server being viewed opens by itself (it can still be closed).
  const serverPath = serverRoutePath(appPaths.server, serverSlug)
  const onServerPage = pathname === serverPath || pathname.startsWith(`${serverPath}/`)
  const [open, setOpen] = React.useState(onServerPage)
  React.useEffect(() => {
    if (onServerPage) {
      setOpen(true)
      requestLibraries()
    }
  }, [onServerPage, requestLibraries])
  // A collapsed entry stands in for the page inside it: the server while it's
  // closed (expanded or minimized sidebar), and Libraries while its list is
  // closed on one of its library's pages.
  const librariesPath = serverRoutePath(appPaths.serverLibraries, serverSlug)
  const onLibraryPage = pathname.startsWith(`${librariesPath}/`)
  const [librariesOpen, setLibrariesOpen] = React.useState(false)
  const usersPath = serverRoutePath(appPaths.serverUsers, serverSlug)
  const selectedUsername = serverUserNav(usersPath, pathname, true).username
  const currentUser = useServerUsername(selectedUsername ? server.id : undefined, selectedUsername || undefined, selectedUsername ? userId : undefined)
  const [usersOpen, setUsersOpen] = React.useState(Boolean(selectedUsername))
  React.useEffect(() => { if (selectedUsername) setUsersOpen(true) }, [selectedUsername])


  const handleSyncLibraries = React.useCallback(async () => {
    requestLibraries()
    await sync()
    await refresh()
  }, [refresh, requestLibraries, sync])

  const handleRetry = React.useCallback(async () => {
    requestLibraries()
    await refresh()
  }, [refresh, requestLibraries])

  const libraryCount =
    hasLoaded && !loading && !librariesError ? libraries.length : null
  const libraryErrorMessage =
    librariesError instanceof Error
      ? librariesError.message
      : "Unable to load libraries."
  const libraryMeta = loading ? (
    <span className="text-[10px] text-muted-foreground">Loading...</span>
  ) : libraryCount !== null ? (
    <SidebarCount value={libraryCount} singular="library" plural="libraries" />
  ) : null
  // This server's service accounts, as its Users page lists them; read once
  // the server's entry is open, like its libraries.
  const userTotal = useUserTotal({ serverId: server.id, enabled: open && hasPermission("view_users") })

  return (
    <Collapsible
      asChild
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) {
          requestLibraries()
        }
      }}
    >
      {/* Collapsed with this server open, one tray runs from the server's
          icon through its page icons. */}
      <SidebarMenuItem style={serverColorStyle(server.service_type, server.color)} className={open ? iconRailGroup : undefined}>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton tooltip={server.server_nickname} isActive={onServerPage && !open} className="pr-12">
            {serviceIcon}
            <span>{server.server_nickname}</span>
          </SidebarMenuButton>
        </CollapsibleTrigger>
        {hasPermission("edit_media_servers") && <SidebarMenuAction
          asChild
          showOnHover
          className="right-8 group-focus-within/menu-item:opacity-0 group-hover/menu-item:opacity-100"
          title="Edit server settings"
          aria-label={`Edit ${server.server_nickname} settings`}
        >
          <Link
            {...appLinks.serverEdit(serviceId, routes.settingsSlug(server))}
            onClick={onNavigate}
          >
            <FontAwesomeIcon icon={faGear} className="text-[11px]" />
          </Link>
        </SidebarMenuAction>}
        <SidebarMenuAction asChild className="right-2 pointer-events-none">
          <span aria-hidden="true">
            <FontAwesomeIcon
              icon={faChevronRight}
              className="text-[11px] transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 group-data-[state=open]/menu-item:rotate-90"
            />
          </span>
        </SidebarMenuAction>
        <CollapsibleContent>
          <SidebarMenuSub>
            {/* The server's own pages; Libraries below expands its library list. */}
            {canViewServer && <SidebarMenuSubItem>
              <SidebarMenuSubButton asChild isActive={pathname === serverRoutePath(appPaths.server, serverSlug)}>
                <Link {...appLinks.server(serverSlug)} activeOptions={{ exact: true }} onClick={onNavigate}>
                  <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
                  <span>Overview</span>
                </Link>
              </SidebarMenuSubButton>
            </SidebarMenuSubItem>}
            {canViewServer && <Collapsible asChild open={usersOpen} onOpenChange={setUsersOpen}>
              <SidebarMenuSubItem className="relative">
                <SidebarMenuSubButton asChild isActive={serverUserNav(usersPath, pathname, usersOpen).usersActive} className="pr-8">
                  <Link {...appLinks.serverUsers(serverSlug)} onClick={onNavigate}>
                    <FontAwesomeIcon icon={faUsers} className="h-4 w-4" /><span>Users</span>
                    {userTotal !== null && <span className="flex items-center justify-center"><SidebarCount value={userTotal} singular="user" plural="users" /></span>}
                  </Link>
                </SidebarMenuSubButton>
                {selectedUsername && <CollapsibleTrigger asChild><button type="button" aria-label={`Show ${server.server_nickname} current user`} className="absolute right-1 top-3.5 flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"><FontAwesomeIcon icon={faChevronRight} className="text-[10px] transition-transform duration-200 group-data-[state=open]/menu-sub-item:rotate-90" /></button></CollapsibleTrigger>}
                {selectedUsername && <CollapsibleContent><SidebarMenuSub><SidebarMenuSubItem><SidebarMenuSubButton asChild isActive><Link {...appLinks.serverUser(serverSlug, selectedUsername)} search={userId ? {id:userId} : {}} onClick={onNavigate}><FontAwesomeIcon icon={faUsers} className="h-3.5 w-3.5" /><span>{currentUser.username ?? selectedUsername}</span></Link></SidebarMenuSubButton></SidebarMenuSubItem></SidebarMenuSub></CollapsibleContent>}
              </SidebarMenuSubItem>
            </Collapsible>}
            {canViewLibraries && LIBRARY_SERVICES.has(server.service_type) && <Collapsible
              asChild
              open={librariesOpen}
              onOpenChange={(next) => {
                setLibrariesOpen(next)
                if (next) {
                  requestLibraries()
                }
              }}
            >
              <SidebarMenuSubItem className="relative">
                {/* The label opens the server's Libraries page; the arrow
                    shows or hides its library list. */}
                <SidebarMenuSubButton asChild isActive={pathname === librariesPath || (onLibraryPage && !librariesOpen)} className="pr-8">
                  <Link {...appLinks.serverLibraries(serverSlug)} onClick={onNavigate}>
                    <FontAwesomeIcon icon={faLayerGroup} className="h-4 w-4" />
                    <span>Libraries</span>
                    {libraryMeta && (
                      <span className="flex items-center justify-center">
                        {libraryMeta}
                      </span>
                    )}
                  </Link>
                </SidebarMenuSubButton>
                <CollapsibleTrigger asChild>
                  <button
                    type="button"
                    aria-label={`Show ${server.server_nickname} libraries`}
                    className="absolute right-1 top-3.5 flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
                  >
                    <FontAwesomeIcon
                      icon={faChevronRight}
                      className="text-[10px] transition-transform duration-200 group-data-[state=open]/menu-sub-item:rotate-90"
                    />
                  </button>
                </CollapsibleTrigger>

                <CollapsibleContent>
                  {loading ? (
                    <div className="space-y-2 px-2 py-2">
                      <Skeleton className="h-3 w-3/4" />
                      <Skeleton className="h-3 w-2/3" />
                      <Skeleton className="h-3 w-1/2" />
                    </div>
                  ) : librariesError ? (
                    <div className="space-y-2 px-2 py-2 text-xs text-muted-foreground">
                      <p>{libraryErrorMessage}</p>
                      <SidebarMenuSubButton asChild size="sm">
                        <button type="button" onClick={handleRetry}>
                          Retry
                        </button>
                      </SidebarMenuSubButton>
                    </div>
                  ) : libraries.length === 0 ? (
                    <div className="space-y-2 px-2 py-2 text-xs text-muted-foreground">
                      <p>No libraries synced yet.</p>
                      {hasPermission("sync_libraries") && <SidebarMenuSubButton asChild size="sm">
                        <button
                          type="button"
                          onClick={handleSyncLibraries}
                          disabled={isSyncing}
                        >
                          <FontAwesomeIcon
                            icon={faRotate}
                            className={`h-3 w-3 ${isSyncing ? "animate-spin" : ""}`}
                          />
                          <span>Sync libraries</span>
                        </button>
                      </SidebarMenuSubButton>}
                    </div>
                  ) : (
                    <SidebarMenuSub>
                      {libraries.map((library) => (
                        <SidebarMenuSubItem key={library.id}>
                          <SidebarMenuSubButton
                            asChild
                            isActive={isLibraryActive(library.id)}
                          >
                            <Link
                              {...appLinks.library(serverSlug, library.id)}
                              onClick={onNavigate}
                            >
                              {/* The library's type, as on the Libraries page; a folder when unknown. */}
                              <FontAwesomeIcon
                                icon={libraryTypeIcon(library.library_type ?? null)}
                                className="h-3.5 w-3.5"
                              />
                              <span>{library.name || "Untitled Library"}</span>
                            </Link>
                          </SidebarMenuSubButton>
                        </SidebarMenuSubItem>
                      ))}
                    </SidebarMenuSub>
                  )}
                </CollapsibleContent>
              </SidebarMenuSubItem>
            </Collapsible>}
            {/* The pages after Libraries (History, Graphs, Resources, Uptime); the ones above are listed with their counts. */}
            {pages.filter((page) => !["Overview", "Users", "Libraries"].includes(page.title)).map((page) => (
              <SidebarMenuSubItem key={page.title}>
                <SidebarMenuSubButton asChild isActive={pathname === serverRoutePath(page.to, serverSlug)}>
                  <Link to={page.to} params={{ serverType: server.service_type, serverId: serverNicknameSlug(server.server_nickname) }} onClick={onNavigate}>
                    <FontAwesomeIcon icon={page.icon} className="h-4 w-4" />
                    <span>{page.title}</span>
                  </Link>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
        {/* Collapsed to icons (desktop only): an open server shows its pages
            as a small rail under its icon, the current one highlighted.
            Clicking a server's icon opens or closes it; the server being
            viewed opens by itself. Expanded and on phones the list above
            shows these pages. */}
        {open && (
          <SidebarIconRail>
            {pages.map((page) => (
              <SidebarMenuButton
                key={page.title}
                asChild
                tooltip={`${server.server_nickname} · ${page.title}`}
                isActive={pathname === serverRoutePath(page.to, serverSlug) || (page.suffix === "/libraries" && pathname.startsWith(`${librariesPath}/`)) || (page.suffix === "/users" && serverUserNav(usersPath, pathname, usersOpen).iconActive)}
                className={iconRailButton}
              >
                <Link
                  to={page.to}
                  params={{ serverType: server.service_type, serverId: serverNicknameSlug(server.server_nickname) }}
                  activeOptions={{ exact: true }}
                  onClick={onNavigate}
                  aria-label={`${server.server_nickname} ${page.title}`}
                >
                  <FontAwesomeIcon icon={page.icon} />
                  <span>{page.title}</span>
                </Link>
              </SidebarMenuButton>
            ))}
          </SidebarIconRail>
        )}
      </SidebarMenuItem>
    </Collapsible >
  )
}

export function NavServers() {
  const { servers } = useServerOptions()
  const { isMobile, setOpenMobile } = useSidebar()
  const { hasPermission } = useAuth()
  const location = useLocation()

  const handleNavLinkClick = () => {
    if (isMobile) {
      setOpenMobile(false)
    }
  }

  if (!servers.length) {
    return null
  }

  const sortedServers = [...servers].sort((a, b) =>
    (a.server_nickname || "").localeCompare(b.server_nickname || "")
  )

  return (
    <SidebarGroup>
      {/* The heading opens the Media Servers page (/admin/servers). */}
      {hasPermission("view_media_servers") ? <SidebarGroupLabel asChild>
        <Link to="/admin/servers" className="account-sidebar-heading-link" aria-current={location.pathname === "/admin/servers" ? "page" : undefined} onClick={handleNavLinkClick}>
          Media Servers
        </Link>
      </SidebarGroupLabel> : <SidebarGroupLabel>Media Servers</SidebarGroupLabel>}
      <SidebarMenu>
        {sortedServers.map((server) => (
          <ServerNavItem
            key={server.id}
            server={server}
            pathname={location.pathname}
            userId={(location.search as {id?: string} | undefined)?.id}
            onNavigate={handleNavLinkClick}
          />
        ))}
      </SidebarMenu>
    </SidebarGroup>
  )
}
