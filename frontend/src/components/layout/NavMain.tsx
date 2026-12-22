"use client"

import { type ReactNode } from "react"
import { Link } from "@tanstack/react-router"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import { faEllipsis } from "@fortawesome/free-solid-svg-icons"

import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"

export function NavMain({
  items,
  label,
  children,
}: {
  /** More entries after the items, such as the Discover group. */
  children?: ReactNode
  /** An optional category label above the items, like "Media Servers". */
  label?: string
  items: {
    title: string
    url: string
    icon?: IconDefinition
    /** A picture instead of an icon, such as an Arr app's logo. */
    iconNode?: ReactNode
    isActive?: boolean
    /** A count shown right after the title, like a server's Libraries count. */
    count?: ReactNode
    statusIndicator?: ReactNode
    actions?: {
      label: string
      icon?: IconDefinition
      iconClassName?: string
      onClick: () => void
      disabled?: boolean
    }[]
  }[]
}) {
  const { isMobile, setOpenMobile } = useSidebar()

  const handleNavLinkClick = () => {
    if (isMobile) {
      setOpenMobile(false)
    }
  }

  return (
    <SidebarGroup>
      {label && <SidebarGroupLabel>{label}</SidebarGroupLabel>}
      <SidebarGroupContent>
        <SidebarMenu>
          {items.map((item) => {
            const hasActions = Boolean(item.actions && item.actions.length > 0)
            return (
              <SidebarMenuItem key={item.url}>
                <SidebarMenuButton asChild tooltip={item.title} isActive={item.isActive}>
                  <Link to={item.url} onClick={handleNavLinkClick}>
                    {item.iconNode ?? (item.icon && <FontAwesomeIcon icon={item.icon} className="h-4 w-4" />)}
                    <span>{item.title}</span>
                    {item.count && <span className="flex items-center justify-center">{item.count}</span>}
                  </Link>
                </SidebarMenuButton>
                {item.statusIndicator && (
                  <span
                    aria-hidden="true"
                    className={cn(
                      "pointer-events-none absolute top-1/2 flex -translate-y-1/2 items-center text-muted-foreground group-data-[collapsible=icon]:hidden",
                      hasActions ? "right-8" : "right-2"
                    )}
                  >
                    {item.statusIndicator}
                  </span>
                )}
                {hasActions && (() => {
                  const actions = item.actions ?? []
                  const allActionsDisabled = actions.every((action) => action.disabled)
                  return (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <SidebarMenuAction
                          showOnHover
                          disabled={allActionsDisabled}
                          className={cn(
                            allActionsDisabled && 'opacity-40'
                          )}
                        >
                          <FontAwesomeIcon icon={faEllipsis} className="h-4 w-4" />
                          <span className="sr-only">More</span>
                        </SidebarMenuAction>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent
                        className="w-48 rounded-lg"
                        side="bottom"
                        align="end"
                      >
                        {actions.map((action, idx) => (
                          <DropdownMenuItem
                            key={idx}
                            disabled={action.disabled}
                            onSelect={(event) => {
                              if (action.disabled) {
                                event.preventDefault()
                                return
                              }
                              action.onClick()
                            }}
                          >
                            {action.icon && (
                              <FontAwesomeIcon
                                icon={action.icon}
                                className={cn("mr-2 h-4 w-4", action.iconClassName)}
                              />
                            )}
                            <span>{action.label}</span>
                          </DropdownMenuItem>
                        ))}
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )
                })()}
              </SidebarMenuItem>
            )
          })}
          {children}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  )
}
