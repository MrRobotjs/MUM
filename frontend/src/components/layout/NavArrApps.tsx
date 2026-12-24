import { useEffect, useState } from "react"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import { faChevronRight, faCircleInfo, faGaugeHigh, faHourglassHalf, faMagnifyingGlass } from "@fortawesome/free-solid-svg-icons"
import { Link, useLocation } from "@tanstack/react-router"

import { ArrMark } from "@/components/arrApps/ArrMark"
import { SidebarCount } from "@/components/layout/SidebarCount"
import { useArrAppSummaries } from "@/hooks/useArrAppSummaries"
import { arrAppSlug, type ArrApp } from "@/lib/arrApps"
import { attentionCount } from "@/lib/stuckDownloads"
import { appLinks } from "@/router/appLinks"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar"

/** An Arr app's own pages, in sidebar order. */
const appPages = (slug: string) => [
  { title: "Overview", path: `/admin/arr-apps/${slug}`, link: appLinks.arrApp(slug), icon: faCircleInfo },
  { title: "Keep searching", path: `/admin/arr-apps/${slug}/keep-searching`, link: appLinks.arrAppKeepSearching(slug), icon: faMagnifyingGlass },
  { title: "Stuck downloads", path: `/admin/arr-apps/${slug}/stuck-downloads`, link: appLinks.arrAppStuckDownloads(slug), icon: faHourglassHalf },
]

/** One app: its name opens its Overview, the arrow shows its pages. */
const ArrAppNavItem = ({ app, slug, attention, pathname, onNavigate }: { app: ArrApp; slug: string; attention: number; pathname: string; onNavigate: () => void }) => {
  const pages = appPages(slug)
  // The app being viewed opens by itself (it can still be closed).
  const onAppPage = pages.some((page) => page.path === pathname)
  const [open, setOpen] = useState(onAppPage)
  useEffect(() => { if (onAppPage) setOpen(true) }, [onAppPage])
  return (
    <Collapsible asChild open={open} onOpenChange={setOpen}>
      <SidebarMenuItem className={open ? "group-data-[collapsible=icon]:rounded-md group-data-[collapsible=icon]:bg-sidebar-accent/50 group-data-[collapsible=icon]:pb-0.5" : undefined}>
        <SidebarMenuButton asChild tooltip={app.name} isActive={onAppPage && !open} className="pr-8">
          <Link {...appLinks.arrApp(slug)} onClick={() => { setOpen(true); onNavigate() }}>
            <ArrMark kind={app.kind} className="size-4" />
            <span>{app.name}</span>
            {attention ? <span className="flex items-center justify-center"><SidebarCount value={attention} singular="download needs attention" plural="downloads need attention" /></span> : null}
          </Link>
        </SidebarMenuButton>
        <CollapsibleTrigger asChild>
          <button type="button" aria-label={`Show ${app.name} pages`}
            className="absolute top-4 right-1 flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground group-data-[collapsible=icon]:hidden hover:bg-sidebar-accent hover:text-sidebar-accent-foreground">
            <FontAwesomeIcon icon={faChevronRight} className="text-[11px] transition-transform duration-200 group-data-[state=open]/menu-item:rotate-90" />
          </button>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {pages.map((page) => (
              <SidebarMenuSubItem key={page.title}>
                <SidebarMenuSubButton asChild isActive={pathname === page.path}>
                  <Link {...page.link} activeOptions={{ exact: true }} onClick={onNavigate}>
                    <FontAwesomeIcon icon={page.icon} className="h-4 w-4" />
                    <span>{page.title}</span>
                  </Link>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
        {/* Collapsed to icons, an open app shows its pages as a small rail
            under its icon, as an open media server does. */}
        {open ? (
          <div className="mt-0.5 hidden flex-col items-center gap-0.5 group-data-[collapsible=icon]:flex">
            {pages.map((page) => (
              <SidebarMenuButton key={page.title} asChild tooltip={`${app.name} · ${page.title}`} isActive={pathname === page.path}
                className="text-sidebar-foreground/70 data-[active=true]:text-sidebar-accent-foreground [&>svg]:size-3.5">
                <Link {...page.link} activeOptions={{ exact: true }} onClick={onNavigate} aria-label={`${app.name} ${page.title}`}>
                  <FontAwesomeIcon icon={page.icon} />
                  <span>{page.title}</span>
                </Link>
              </SidebarMenuButton>
            ))}
          </div>
        ) : null}
      </SidebarMenuItem>
    </Collapsible>
  )
}

/** Arr Apps: the overview of them all, then each app with its pages. */
export function NavArrApps({ apps }: { apps: ArrApp[] }) {
  const { data: summaries } = useArrAppSummaries()
  const { isMobile, setOpenMobile } = useSidebar()
  const { pathname } = useLocation()
  const onNavigate = () => { if (isMobile) setOpenMobile(false) }
  return (
    <SidebarGroup>
      <SidebarGroupLabel>Arr Apps</SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton asChild tooltip="Overview" isActive={pathname === "/admin/arr-apps"}>
              <Link {...appLinks.arrAppsOverview()} onClick={onNavigate}>
                <FontAwesomeIcon icon={faGaugeHigh} className="h-4 w-4" />
                <span>Overview</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
          {[...apps].sort((a, b) => a.name.localeCompare(b.name)).map((app) => {
            const stuck = summaries?.find((row) => row.app_id === app.id)?.stuck_downloads
            return <ArrAppNavItem key={app.id} app={app} slug={arrAppSlug(apps, app)} attention={attentionCount(stuck)} pathname={pathname} onNavigate={onNavigate} />
          })}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  )
}
