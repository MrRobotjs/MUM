import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import {
  faCircleCheck,
  faCircleInfo,
  faTriangleExclamation,
  faCircleXmark,
} from "@fortawesome/free-solid-svg-icons"
import { Toaster as Sonner, type ToasterProps } from "sonner"
import { Spinner } from "@/components/ui/spinner"
import { useTheme } from "@/contexts/ThemeContext"
import { useIsMobile } from "@/hooks/use-mobile"

const Toaster = ({ ...props }: ToasterProps) => {
  // Follows the app's theme setting, so toasts change with it.
  const { theme } = useTheme()
  // On a phone dialogs rise from the bottom and end in their buttons, so toasts
  // show at the top, clear of them.
  const isMobile = useIsMobile()

  return (
    <Sonner
      theme={theme}
      className="toaster group [transition:transform_400ms,bottom_200ms]! motion-reduce:transition-none!"
      position={isMobile ? "top-center" : "bottom-right"}
      // Higher while a save bar shows (useToastsAbove), so its buttons stay clear.
      offset={{ bottom: "var(--toast-bottom, 24px)" }}
      closeButton
      icons={{
        success: <FontAwesomeIcon icon={faCircleCheck} className="size-4" />,
        info: <FontAwesomeIcon icon={faCircleInfo} className="size-4" />,
        warning: <FontAwesomeIcon icon={faTriangleExclamation} className="size-4" />,
        error: <FontAwesomeIcon icon={faCircleXmark} className="size-4" />,
        loading: <Spinner className="size-4" />,
      }}
      style={
        {
          "--normal-bg": "var(--surface-raised)",
          "--normal-text": "var(--surface-raised-foreground)",
          "--normal-border": "var(--border)",
          "--border-radius": "var(--radius)",
        } as React.CSSProperties
      }
      {...props}
    />
  )
}

export { Toaster }
