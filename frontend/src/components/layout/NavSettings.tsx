import * as React from "react"
"use client"

import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import {
  faGear,
  faSliders,
  faUsers,
  faUserGroup,
  faUserCircle,
  faTags,
  faServer,
  faCloudArrowDown,
  faCode,
  faClockRotateLeft,
  faHardDrive,
  faChevronRight,
  faBook,
  faCircleInfo,
  faNetworkWired,
  faBoxArchive,
  faPlug,
  faBell,
  faCompass,
  faCreditCard,
  faScrewdriverWrench,
} from "@fortawesome/free-solid-svg-icons"
import { Link, useLocation } from "@tanstack/react-router"
import { useAuth } from '../../contexts/AuthContext'
import { appPaths } from '../../router/appLinks'
import { canOpenPage } from '../../router/routePaths'
import { usePeopleReview } from '../users/PeopleReview'
import { SidebarCount } from './SidebarCount'

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar"
import { SidebarIconRail, iconRailButton, iconRailGroup } from "./SidebarIconRail"

type NavItem = {
  title: string
  url: string
  icon: IconDefinition
  /** What waits for a decision there, shown after the title. */
  count?: React.ReactNode
  /** Opens in a new tab: the page has no sidebar to come back with. */
  newTab?: boolean
}

type NavSection = {
  title: string
  icon: IconDefinition
  items: NavItem[]
}

// A collapsible Settings section, open while one of its pages is shown. Its
// title is highlighted when it stands in for that page: while it is closed.
function SettingsSection({ active, children }: { active: boolean; children: (section: { open: boolean; highlighted: boolean }) => React.ReactElement }) {
  const [open, setOpen] = React.useState(active)
  React.useEffect(() => { if (active) setOpen(true) }, [active])
  return <Collapsible asChild open={open} onOpenChange={setOpen}>{children({ open, highlighted: active && !open })}</Collapsible>
}

// One page of a section, as its icon and name. The menu button around it adds the rest of the props.
function SettingsPageLink({ page, onNavigate, ...props }: { page: NavItem; onNavigate: () => void } & Omit<React.ComponentProps<"a">, "href" | "onClick">) {
  const content = (
    <>
      <FontAwesomeIcon icon={page.icon} className="h-4 w-4" />
      <span>{page.title}</span>
      {page.count}
    </>
  )
  return page.newTab
    ? <a {...props} href={page.url} target="_blank" rel="noopener noreferrer">{content}</a>
    : <Link {...props} to={page.url} onClick={onNavigate}>{content}</Link>
}

/** The Settings sidebar, with the pages this account can open. */
export function NavSettings() {
  const { isMobile, setOpenMobile } = useSidebar()
  const location = useLocation()
  const { hasPermission } = useAuth()
  const waiting = usePeopleReview().total
  const reviews = waiting ? <SidebarCount value={waiting} singular="account to review" plural="accounts to review" /> : null

  const handleNavLinkClick = () => {
    if (isMobile) {
      setOpenMobile(false)
    }
  }

  // Helper function to check if a nav item is active
  const isNavItemActive = (url: string) => {
    // Exact match
    if (location.pathname === url) return true

    // For settings pages with sub-routes (e.g., /admin/settings/media-servers/[serviceId])
    if (location.pathname.startsWith(url + '/')) return true

    return false
  }

  type SettingsItem = NavItem | NavSection

  const settingsItems: SettingsItem[] = [
    {
      title: 'General',
      url: '/admin/settings/general',
      icon: faSliders,
    },
    {
      title: 'Users & Access',
      icon: faUsers,
      items: [
        {
          title: 'People',
          url: appPaths.people,
          icon: faUserGroup,
          count: reviews,
        },
        {
          title: 'Roles',
          url: '/admin/settings/roles',
          icon: faUserCircle,
        },
        {
          title: 'Badges',
          url: '/admin/settings/badges',
          icon: faTags,
        },
        {
          title: 'General',
          url: '/admin/settings/users/general',
          icon: faGear,
        },
      ],
    },
    {
      title: 'Media Servers',
      url: '/admin/settings/media-servers',
      icon: faServer,
    },
    {
      title: 'Arr Apps',
      url: appPaths.arrAppsSettings,
      icon: faCloudArrowDown,
    },
    {
      title: 'Integrations',
      url: '/admin/settings/integrations',
      icon: faPlug,
    },
    {
      title: 'Discover',
      url: '/admin/settings/discover',
      icon: faCompass,
    },
    {
      title: 'Subscriptions',
      url: appPaths.subscriptionSettings,
      icon: faCreditCard,
    },
    {
      title: 'Destinations',
      url: appPaths.destinations,
      icon: faBell,
    },
    {
      title: 'System',
      icon: faScrewdriverWrench,
      items: [
        {
          title: 'Info',
          url: '/admin/settings/info',
          icon: faCircleInfo,
        },
        {
          title: 'Network',
          url: '/admin/settings/network',
          icon: faNetworkWired,
        },
        {
          title: 'Backups',
          url: '/admin/settings/backups',
          icon: faBoxArchive,
        },
        {
          title: 'Jobs',
          url: '/admin/settings/jobs',
          icon: faClockRotateLeft,
        },
        {
          title: 'Cache',
          url: '/admin/settings/cache',
          icon: faHardDrive,
        },
        {
          title: 'API Docs',
          url: '/admin/api-docs',
          icon: faBook,
          newTab: true,
        },
        {
          title: 'API Debug',
          url: '/admin/settings/api-debug',
          icon: faCode,
        },
      ],
    },
  ]

  const isNavSection = (item: SettingsItem): item is NavSection => {
    return 'items' in item
  }

  const opens = (item: NavItem) => canOpenPage(item.url, hasPermission)
  const shownItems = settingsItems
    .map((item) => isNavSection(item) ? { ...item, items: item.items.filter(opens) } : item)
    .filter((item) => isNavSection(item) ? item.items.length > 0 : opens(item))

  return (
    <SidebarGroup>
      <SidebarGroupLabel>Settings</SidebarGroupLabel>
      <SidebarMenu>
        {shownItems.map((item) => {
          // Check if it's a section (has items) or a simple nav item
          if (isNavSection(item)) {
            // Collapsible section
            // Check if any sub-item is active to keep the section open
            const isAnySubItemActive = item.items.some((subItem) => isNavItemActive(subItem.url))

            return (
              <SettingsSection key={item.title} active={isAnySubItemActive}>
                {({ open, highlighted }) => (
                  <SidebarMenuItem className={open ? iconRailGroup : undefined}>
                    <CollapsibleTrigger asChild>
                      <SidebarMenuButton tooltip={item.title} isActive={highlighted}>
                        <FontAwesomeIcon icon={item.icon} className="h-4 w-4" />
                        <span>{item.title}</span>
                        {open ? null : item.items.find((subItem) => subItem.count)?.count}
                        <FontAwesomeIcon
                          icon={faChevronRight}
                          className="text-[11px] ml-auto h-4 w-4 transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 group-data-[state=open]/menu-item:rotate-90"
                        />
                      </SidebarMenuButton>
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                      <SidebarMenuSub>
                        {item.items.map((subItem) => (
                          <SidebarMenuSubItem key={subItem.title}>
                            <SidebarMenuSubButton asChild isActive={isNavItemActive(subItem.url)}>
                              <SettingsPageLink page={subItem} onNavigate={handleNavLinkClick} />
                            </SidebarMenuSubButton>
                          </SidebarMenuSubItem>
                        ))}
                      </SidebarMenuSub>
                    </CollapsibleContent>
                    {open && (
                      <SidebarIconRail>
                        {item.items.map((subItem) => (
                          <SidebarMenuButton key={subItem.title} asChild tooltip={`${item.title} · ${subItem.title}`} isActive={isNavItemActive(subItem.url)} className={iconRailButton}>
                            <SettingsPageLink page={subItem} onNavigate={handleNavLinkClick} aria-label={`${item.title} ${subItem.title}`} />
                          </SidebarMenuButton>
                        ))}
                      </SidebarIconRail>
                    )}
                  </SidebarMenuItem>
                )}
              </SettingsSection>
            )
          } else {
            // Simple nav item
            return (
              <SidebarMenuItem key={item.title}>
              <SidebarMenuButton asChild tooltip={item.title} isActive={isNavItemActive(item.url)}>
                <Link to={item.url} onClick={handleNavLinkClick}>
                    <FontAwesomeIcon icon={item.icon} className="h-4 w-4" />
                    <span>{item.title}</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            )
          }
        })}
      </SidebarMenu>
    </SidebarGroup>
  )
}
