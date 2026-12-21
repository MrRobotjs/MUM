import { useLayoutEffect, useRef, type ReactNode } from "react"
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"

import { cn } from "@/lib/utils"
import { useIsMobile } from "@/hooks/use-mobile"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"

/**
 * Desktop width. On a phone every size is a bottom sheet; on a tablet "lg"
 * steps down to the "md" width.
 * - sm: notes, confirmations and short forms (512px)
 * - md: most forms and detail views (672px)
 * - lg: large working dialogs (1024px)
 */
export type ResponsiveDialogSize = "sm" | "md" | "lg"

const dialogSizes: Record<ResponsiveDialogSize, string> = {
  sm: "",
  md: "sm:max-w-2xl",
  lg: "sm:max-w-2xl lg:max-w-5xl",
}

type ResponsiveDialogProps = {
  size?: ResponsiveDialogSize
  open: boolean
  onOpenChange: (open: boolean) => void
  title?: ReactNode
  /** Shown in a circle before the title. */
  icon?: IconDefinition
  /** destructive tints the icon for dialogs that remove or delete. */
  tone?: "default" | "destructive"
  description?: ReactNode
  /** Keeps the description for screen readers only. */
  hideDescription?: boolean
  children: ReactNode
  footer?: ReactNode
  contentClassName?: string
  bodyClassName?: string
  footerClassName?: string
  sheetSide?: "top" | "right" | "bottom" | "left"
  headerClassName?: string
  /** A picture faded in behind the title and description. */
  backdrop?: string | null
  /** Replaces returning focus to what was focused when the dialog opened. */
  onCloseAutoFocus?: (event: Event) => void
}

/** The faded picture behind a header; the header is its own stacking context so the text stays on top. */
const Backdrop = ({ url }: { url: string }) => (
  <div aria-hidden className="pointer-events-none absolute inset-0 -z-10">
    <img src={url} alt="" className="h-full w-full object-cover opacity-40" />
    <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
  </div>
)

// Every dialog has the same frame: a raised header bar, a body that alone
// scrolls, and a raised footer bar that stays at the bottom.
const headerBar = "-mx-6 -mt-6 border-b border-border bg-surface-raised px-6 py-3 pr-12"
const footerBar = "-mx-6 -mb-6 shrink-0 border-t border-border bg-surface-raised px-6 py-3"
const bodyFrame = "min-h-0 flex-1 overflow-y-auto"

/** The icon's circle, beside the title and description. */
const IconCircle = ({ icon, tone }: { icon: IconDefinition; tone: "default" | "destructive" }) => (
  <span aria-hidden className={cn("flex size-9 shrink-0 items-center justify-center rounded-full", tone === "destructive" ? "bg-destructive/15 text-destructive" : "bg-primary/20 text-primary")}>
    <FontAwesomeIcon icon={icon} />
  </span>
)

export function ResponsiveDialog({
  open,
  onOpenChange,
  size = "sm",
  title,
  description,
  children,
  footer,
  contentClassName,
  bodyClassName,
  footerClassName,
  sheetSide = "bottom",
  headerClassName,
  icon,
  tone = "default",
  hideDescription = false,
  backdrop,
  onCloseAutoFocus,
}: ResponsiveDialogProps) {
  const isMobile = useIsMobile()

  const returnFocus = useRef<HTMLElement | null>(null)

  // These dialogs are opened from state rather than a Radix trigger, so Radix
  // has no trigger to restore focus to on close. Remember the element that was
  // focused when the dialog opened (before Radix moves focus inside it).
  useLayoutEffect(() => {
    if (!open) return
    const active = document.activeElement
    returnFocus.current =
      active instanceof HTMLElement && active !== document.body ? active : null
  }, [open])

  const handleCloseAutoFocus = (event: Event) => {
    if (onCloseAutoFocus) {
      returnFocus.current = null
      onCloseAutoFocus(event)
      return
    }
    const target = returnFocus.current
    returnFocus.current = null
    if (target?.isConnected) {
      event.preventDefault()
      target.focus()
    }
  }

  const handleOpenChange = (value: boolean) => {
    onOpenChange(value)
  }

  // The title and description stack beside the icon, which sits centred
  // against both.
  const heading = (text: ReactNode) =>
    icon ? (
      <div className="flex items-center gap-3">
        <IconCircle icon={icon} tone={tone} />
        <div className="flex min-w-0 flex-1 flex-col gap-1">{text}</div>
      </div>
    ) : (
      text
    )
  const descriptionClassName = hideDescription ? "sr-only" : undefined

  if (isMobile) {
    return (
      <Sheet open={open} onOpenChange={handleOpenChange}>
        <SheetContent
          onCloseAutoFocus={handleCloseAutoFocus}
          side={sheetSide}
          // The same padding as the desktop dialog, so the header and footer
          // bars reach the edges on a phone too. dvh keeps the sheet inside
          // the visible screen while the browser's toolbar is showing.
          className={cn(
            "flex h-auto max-h-[85vh] flex-col overflow-hidden rounded-t-xl p-6",
            contentClassName,
            "max-h-[85dvh]"
          )}
        >
          {(title || description) && (
            <SheetHeader className={cn("gap-1.5", backdrop ? "relative isolate -mx-6 -mt-6 overflow-hidden rounded-t-xl px-6 pt-10 pb-4" : cn(headerBar, "rounded-t-xl"), headerClassName)}>
              {backdrop ? <Backdrop url={backdrop} /> : null}
              {heading(<>
                {title ? <SheetTitle className="leading-snug">{title}</SheetTitle> : null}
                {description ? <SheetDescription className={descriptionClassName}>{description}</SheetDescription> : null}
              </>)}
            </SheetHeader>
          )}
          <div className={cn(bodyFrame, bodyClassName)}>
            {children}
          </div>
          {footer ? (
            <div className={cn("flex flex-col-reverse gap-2", footerBar, footerClassName, "rounded-b-none")}>
              {footer}
            </div>
          ) : null}
        </SheetContent>
      </Sheet>
    )
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        className={cn("flex max-h-[85vh] flex-col", dialogSizes[size], contentClassName)}
        onCloseAutoFocus={handleCloseAutoFocus}
      >
        {(title || description) && (
          <DialogHeader className={cn("gap-1.5", backdrop ? "relative isolate -mx-6 -mt-6 overflow-hidden rounded-t-lg px-6 pt-12 pb-4" : cn(headerBar, "rounded-t-lg"), headerClassName)}>
            {backdrop ? <Backdrop url={backdrop} /> : null}
            {heading(<>
              {title ? <DialogTitle className="leading-snug">{title}</DialogTitle> : null}
              {description ? <DialogDescription className={descriptionClassName}>{description}</DialogDescription> : null}
            </>)}
          </DialogHeader>
        )}
        <div className={cn(bodyFrame, bodyClassName)}>
          {children}
        </div>
        {footer ? (
          <DialogFooter className={cn(footerBar, "rounded-b-lg", footerClassName)}>
            {footer}
          </DialogFooter>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

export default ResponsiveDialog
