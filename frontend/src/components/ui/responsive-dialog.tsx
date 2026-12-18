import { useLayoutEffect, useRef, type ReactNode } from "react"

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
  description?: ReactNode
  children: ReactNode
  footer?: ReactNode
  contentClassName?: string
  bodyClassName?: string
  footerClassName?: string
  sheetSide?: "top" | "right" | "bottom" | "left"
  /**
   * When true, pins the footer to the bottom of the dialog/sheet with a subtle background.
   */
  stickyFooter?: boolean
  headerClassName?: string
  /** A picture faded in behind the title and description. */
  backdrop?: string | null
}

/** The faded picture behind a header; the header is its own stacking context so the text stays on top. */
const Backdrop = ({ url }: { url: string }) => (
  <div aria-hidden className="pointer-events-none absolute inset-0 -z-10">
    <img src={url} alt="" className="h-full w-full object-cover opacity-40" />
    <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
  </div>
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
  stickyFooter = false,
  headerClassName,
  backdrop,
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

  if (isMobile) {
    return (
      <Sheet open={open} onOpenChange={handleOpenChange}>
        <SheetContent
          onCloseAutoFocus={handleCloseAutoFocus}
          side={sheetSide}
          // The same padding as the desktop dialog, so headers and footers
          // that reach the edges with -mx-6/-mt-6/-mb-6 line up on a phone
          // too. dvh keeps the sheet inside the visible screen while the
          // browser's toolbar is showing.
          className={cn(
            "flex h-auto max-h-[85vh] flex-col overflow-hidden rounded-t-xl p-6",
            contentClassName,
            "max-h-[85dvh]"
          )}
        >
          {(title || description) && (
            <SheetHeader className={cn("p-0 pr-6", backdrop && "relative isolate -mx-6 -mt-6 overflow-hidden rounded-t-xl px-6 pt-10 pb-4", headerClassName)}>
              {backdrop ? <Backdrop url={backdrop} /> : null}
              {title ? <SheetTitle>{title}</SheetTitle> : null}
              {description ? (
                <SheetDescription>{description}</SheetDescription>
              ) : null}
            </SheetHeader>
          )}
          <div
            className={cn("min-h-0 flex-1 overflow-y-auto", bodyClassName)}
          >
            {children}
          </div>
          {footer ? (
            <div
              className={cn(
                "-mx-6 -mb-6 flex flex-col-reverse gap-2 rounded-none border-t border-border bg-background/95 px-6 py-4 sm:flex-row sm:justify-end",
                stickyFooter ? "sticky bottom-0 z-10" : "",
                footerClassName,
                "rounded-b-none"
              )}
            >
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
        className={cn(dialogSizes[size], contentClassName)}
        onCloseAutoFocus={handleCloseAutoFocus}
      >
        {(title || description) && (
          <DialogHeader className={cn(backdrop && "relative isolate -mx-6 -mt-6 overflow-hidden rounded-t-lg px-6 pt-12 pb-4", headerClassName)}>
            {backdrop ? <Backdrop url={backdrop} /> : null}
            {title ? <DialogTitle>{title}</DialogTitle> : null}
            {description ? (
              <DialogDescription>{description}</DialogDescription>
            ) : null}
          </DialogHeader>
        )}
        <div className={cn("max-h-[70vh] overflow-y-auto", bodyClassName)}>
          {children}
        </div>
        {footer ? (
          <DialogFooter
            className={cn(
              stickyFooter ? "sticky bottom-0 z-10 border-t border-border bg-background/95" : "",
              footerClassName
            )}
          >
            {footer}
          </DialogFooter>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

export default ResponsiveDialog
