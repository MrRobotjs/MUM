import * as React from "react"
"use client"

import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import {
  faGear,
  faSliders,
  faUsers,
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
  faPlug,
  faBell,
  faCompass,
  faCreditCard,
  faScrewdriverWrench,
} from "@fortawesome/free-solid-svg-icons"
import { Link, useLocation } from "@tanstack/react-router"
import { appPaths } from '../../router/appLinks'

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
import { useAuth } from "@/contexts/AuthContext"
import { SidebarIconRail, iconRailButton, iconRailGroup } from "./SidebarIconRail"

type NavItem = {
  title: string
  url: string
  icon: IconDefinition
  permission?: string
  /** Opens in a new tab: the page has no sidebar to come back with. */
  newTab?: boolean
}

type NavSection = {
  title: string
  icon: IconDefinition
  permission?: string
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
    </>
  )
  return page.newTab
    ? <a {...props} href={page.url} target="_blank" rel="noopener noreferrer">{content}</a>
    : <Link {...props} to={page.url} onClick={onNavigate}>{content}</Link>
}

export function NavSettings() {
  const { hasPermission, hasAnyPermission, isOwner } = useAuth()
  const { isMobile, setOpenMobile } = useSidebar()
  const location = useLocation()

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
      permission: 'manage_general_settings',
    },
    {
      title: 'Users',
      icon: faUsers,
      items: [
        {
          title: 'General',
          url: '/admin/settings/users/general',
          icon: faGear,
          permission: 'manage_users_general',
        },
        {
          title: 'Badges',
          url: '/admin/settings/badges',
          icon: faTags,
          permission: 'manage_roles',
        },
        {
          title: 'Roles',
          url: '/admin/settings/roles',
          icon: faUserCircle,
          permission: 'manage_roles',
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
      permission: 'administrator',
    },
    {
      title: 'Integrations',
      url: '/admin/settings/integrations',
      icon: faPlug,
      permission: 'manage_discord_settings',
    },
    {
      title: 'Discover',
      url: '/admin/settings/discover',
      icon: faCompass,
      permission: 'manage_discord_settings',
    },
    {
      title: 'Subscriptions',
      url: appPaths.subscriptionSettings,
      icon: faCreditCard,
      permission: 'administrator',
    },
    {
      title: 'Destinations',
      url: appPaths.destinations,
      icon: faBell,
      permission: 'manage_discord_settings',
    },
    {
      title: 'System',
      icon: faScrewdriverWrench,
      items: [
        {
          title: 'Info',
          url: '/admin/settings/info',
          icon: faCircleInfo,
          permission: 'manage_advanced_settings',
        },
        {
          title: 'Network',
          url: '/admin/settings/network',
          icon: faNetworkWired,
          permission: 'manage_advanced_settings',
        },
        {
          title: 'Jobs',
          url: '/admin/settings/jobs',
          icon: faClockRotateLeft,
          permission: 'manage_advanced_settings',
        },
        {
          title: 'Cache',
          url: '/admin/settings/cache',
          icon: faHardDrive,
          permission: 'manage_advanced_settings',
        },
        {
          title: 'API Docs',
          url: '/admin/api-docs',
          icon: faBook,
          permission: 'manage_advanced_settings',
          newTab: true,
        },
        {
          title: 'API Debug',
          url: '/admin/settings/api-debug',
          icon: faCode,
          permission: 'manage_advanced_settings',
        },
      ],
    },
  ]

  const canAccessSettings =
    isOwner ||
    hasAnyPermission(
      'manage_general_settings',
      'manage_discord_settings',
      'manage_advanced_settings'
    )

  const filterByPermission = (item: NavItem) => {
    if (!item.permission) return true
    return isOwner || hasPermission(item.permission)
  }

  const filterSectionByPermission = (section: NavSection) => {
    if (!section.permission && section.items.every((item) => !item.permission)) return true
    if (isOwner) return true
    if (section.permission && !hasPermission(section.permission)) return false
    return section.items.some(filterByPermission)
  }

  const isNavSection = (item: SettingsItem): item is NavSection => {
    return 'items' in item
  }

  if (!canAccessSettings) {
    return null
  }

  return (
    <SidebarGroup>
      <SidebarGroupLabel>Settings</SidebarGroupLabel>
      <SidebarMenu>
        {settingsItems.map((item) => {
          // Check if it's a section (has items) or a simple nav item
          if (isNavSection(item)) {
            // Collapsible section
            if (!filterSectionByPermission(item)) return null
            const visibleItems = item.items.filter(filterByPermission)
            if (visibleItems.length === 0) return null

            // Check if any sub-item is active to keep the section open
            const isAnySubItemActive = visibleItems.some((subItem) => isNavItemActive(subItem.url))

            return (
              <SettingsSection key={item.title} active={isAnySubItemActive}>
                {({ open, highlighted }) => (
                  <SidebarMenuItem className={open ? iconRailGroup : undefined}>
                    <CollapsibleTrigger asChild>
                      <SidebarMenuButton tooltip={item.title} isActive={highlighted}>
                        <FontAwesomeIcon icon={item.icon} className="h-4 w-4" />
                        <span>{item.title}</span>
                        <FontAwesomeIcon
                          icon={faChevronRight}
                          className="text-[11px] ml-auto h-4 w-4 transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 group-data-[state=open]/menu-item:rotate-90"
                        />
                      </SidebarMenuButton>
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                      <SidebarMenuSub>
                        {visibleItems.map((subItem) => (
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
                        {visibleItems.map((subItem) => (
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
            if (!filterByPermission(item)) return null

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
