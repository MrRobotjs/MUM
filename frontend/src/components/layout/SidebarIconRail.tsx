import type { ReactNode } from "react"

/** For the menu item of an open group: groups its icon with the rail below it. */
export const iconRailGroup = "group-data-[collapsible=icon]:rounded-md group-data-[collapsible=icon]:bg-sidebar-accent/50 group-data-[collapsible=icon]:pb-0.5"

/** The look of one page in the rail. */
export const iconRailButton = "text-sidebar-foreground/70 data-[active=true]:text-sidebar-accent-foreground [&>svg]:size-3.5"

/** With the sidebar minimized to icons, an open group's pages as small icons under its own. */
export function SidebarIconRail({ children }: { children: ReactNode }) {
  return <div className="mt-0.5 hidden flex-col items-center gap-0.5 group-data-[collapsible=icon]:flex">{children}</div>
}
