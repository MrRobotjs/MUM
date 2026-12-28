import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"

import { cn } from "@/lib/utils"

const TONES = {
  default: "bg-primary/20 text-primary",
  success: "bg-green-500/15 text-green-700 dark:text-green-400",
  warning: "bg-amber-500/15 text-amber-700 dark:text-amber-400",
  destructive: "bg-destructive/15 text-destructive",
}

/** The icon's circle in a dialog's or drawer's header or a list, beside the title and description. */
export const IconCircle = ({ icon, tone = "default", className }: { icon: IconDefinition; tone?: keyof typeof TONES; className?: string }) => (
  <span aria-hidden className={cn("flex size-9 shrink-0 items-center justify-center rounded-full", TONES[tone], className)}>
    <FontAwesomeIcon icon={icon} />
  </span>
)
