import type { ReactNode } from "react"
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import { faFilter, faXmark } from "@fortawesome/free-solid-svg-icons"

import { useReturnFocus } from "@/hooks/useReturnFocus"
import { activeFiltersLabel } from "@/lib/activeFilters"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { IconCircle } from "@/components/ui/icon-circle"
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"

type SideDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  icon: IconDefinition
  title: string
  /** Shown in a badge after the title; nothing is shown for 0. */
  count?: number
  /** What the count means, for screen readers. */
  countLabel?: string
  /** A small line under the title. */
  description?: ReactNode
  /** Buttons for the bar at the bottom; without them there is no bar. */
  actions?: ReactNode
  /** A button in the header, before Close. It takes the icon's place on a phone. */
  headerAction?: ReactNode
  /** A bar at the bottom for a note or a link, instead of buttons. */
  footer?: ReactNode
  onEscapeKeyDown?: (event: KeyboardEvent) => void
  children: ReactNode
}

/**
 * The drawer that slides in from the right. Its header and bottom bar stay in
 * place while the body scrolls, and on a phone it leaves a 48px strip of the
 * page showing, which closes it when tapped.
 */
export function SideDrawer({ open, onOpenChange, icon, title, count, countLabel, description, actions, headerAction, footer, onEscapeKeyDown, children }: SideDrawerProps) {
  const returnFocus = useReturnFocus(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        className="w-[calc(100%-3rem)] gap-0 sm:max-w-md"
        closeButton={false}
        onCloseAutoFocus={returnFocus}
        onEscapeKeyDown={onEscapeKeyDown}
        // Radix warns about a missing description unless told there is none.
        {...(description || countLabel ? {} : { "aria-describedby": undefined })}
      >
        <SheetHeader className="min-h-16 shrink-0 flex-row items-center gap-3 border-b border-border bg-surface-raised py-2.5 pr-3 pl-4">
          <IconCircle icon={icon} className={headerAction ? "max-sm:hidden" : undefined} />
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <SheetTitle className="truncate leading-snug">{title}</SheetTitle>
              {count ? <Badge aria-hidden className="min-w-5.5 px-1.5 font-semibold tabular-nums">{count}</Badge> : null}
            </div>
            {description ? <SheetDescription className="truncate">{description}</SheetDescription>
              : countLabel ? <SheetDescription className="sr-only">{countLabel}</SheetDescription> : null}
          </div>
          {headerAction}
          <SheetClose asChild>
            <Button type="button" variant="ghost" size="icon" aria-label="Close" className="text-muted-foreground"><FontAwesomeIcon icon={faXmark} /></Button>
          </SheetClose>
        </SheetHeader>
        <div className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain p-4">{children}</div>
        {actions ? <div data-drawer-actions className="flex shrink-0 gap-2 border-t border-border bg-surface-raised px-4 py-3 *:flex-1">{actions}</div> : null}
        {footer ? <div data-drawer-footer className="flex min-h-14 shrink-0 items-center justify-between gap-3 border-t border-border bg-surface-raised px-4 text-sm text-muted-foreground">{footer}</div> : null}
      </SheetContent>
    </Sheet>
  )
}

/** The drawer behind a Filters button. Filters apply as they are picked; Done only closes it. */
export function FilterDrawer({ active, onClear, ...drawer }: Pick<SideDrawerProps, "open" | "onOpenChange" | "onEscapeKeyDown" | "children"> & {
  /** How many filters are on. */
  active: number
  onClear: () => void
}) {
  return (
    <SideDrawer {...drawer} icon={faFilter} title="Filters" count={active} countLabel={activeFiltersLabel(active)}
      actions={<>
        <Button type="button" variant="outline" onClick={onClear} disabled={active === 0}>Clear All</Button>
        <SheetClose asChild><Button type="button">Done</Button></SheetClose>
      </>} />
  )
}
