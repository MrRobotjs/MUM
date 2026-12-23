import { useState } from "react"
import { Link, useLocation } from "@tanstack/react-router"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import { faChevronRight, faCompass, faFilm, faMusic, faTv } from "@fortawesome/free-solid-svg-icons"
import { discoverNav } from "@/lib/discover"
import { appPaths } from "@/router/appLinks"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import {
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar"

const PAGES = [
  { title: "Movies", to: appPaths.discoverMovies, icon: faFilm, key: "movies" },
  { title: "TV Shows", to: appPaths.discoverTvShows, icon: faTv, key: "tv" },
  { title: "Music", to: appPaths.discoverMusic, icon: faMusic, key: "music" },
] as const

/**
 * Discover in the sidebar: the name opens Discover, the arrow shows its
 * Movies, TV Shows and Music pages. It opens by itself on any Discover page.
 * Collapsed to icons, an open group shows its pages as a small rail under
 * its icon with the current one highlighted, like a media server.
 */
export function NavDiscover() {
  const { pathname } = useLocation()
  const { isMobile, setOpenMobile } = useSidebar()
  const nav = discoverNav(pathname)
  const [open, setOpen] = useState(nav.inDiscover)
  const [wasIn, setWasIn] = useState(nav.inDiscover)
  if (wasIn !== nav.inDiscover) {
    setWasIn(nav.inDiscover)
    if (nav.inDiscover) setOpen(true)
  }
  const onNavigate = () => {
    if (isMobile) setOpenMobile(false)
  }

  return (
    <Collapsible asChild open={open} onOpenChange={setOpen}>
      <SidebarMenuItem className={open ? "group-data-[collapsible=icon]:rounded-md group-data-[collapsible=icon]:bg-sidebar-accent/50 group-data-[collapsible=icon]:pb-0.5" : undefined}>
        <SidebarMenuButton asChild tooltip="Discover" isActive={nav.home} className="pr-8">
          <Link to={appPaths.discover} onClick={onNavigate}>
            <FontAwesomeIcon icon={faCompass} className="h-4 w-4" />
            <span>Discover</span>
          </Link>
        </SidebarMenuButton>
        <CollapsibleTrigger asChild>
          <SidebarMenuAction aria-label={open ? "Hide Discover pages" : "Show Discover pages"}>
            <FontAwesomeIcon icon={faChevronRight} className="text-[11px] transition-transform duration-200 group-data-[state=open]/menu-item:rotate-90" />
          </SidebarMenuAction>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {PAGES.map((page) => (
              <SidebarMenuSubItem key={page.key}>
                <SidebarMenuSubButton asChild isActive={nav[page.key]}>
                  <Link to={page.to} onClick={onNavigate}>
                    <FontAwesomeIcon icon={page.icon} className="h-4 w-4" />
                    <span>{page.title}</span>
                  </Link>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
        {open && (
          <div className="mt-0.5 hidden flex-col items-center gap-0.5 group-data-[collapsible=icon]:flex">
            {PAGES.map((page) => (
              <SidebarMenuButton
                key={page.key}
                asChild
                tooltip={`Discover · ${page.title}`}
                isActive={nav[page.key]}
                className="text-sidebar-foreground/70 data-[active=true]:text-sidebar-accent-foreground [&>svg]:size-3.5"
              >
                <Link to={page.to} onClick={onNavigate} aria-label={`Discover ${page.title}`}>
                  <FontAwesomeIcon icon={page.icon} />
                  <span>{page.title}</span>
                </Link>
              </SidebarMenuButton>
            ))}
          </div>
        )}
      </SidebarMenuItem>
    </Collapsible>
  )
}
