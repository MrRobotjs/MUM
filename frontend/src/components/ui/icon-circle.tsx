import type { IconDefinition } from "@fortawesome/fontawesome-svg-core"
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"

import { cn } from "@/lib/utils"

/** The icon's circle in a dialog's or drawer's header, beside the title and description. */
export const IconCircle = ({ icon, tone = "default" }: { icon: IconDefinition; tone?: "default" | "destructive" }) => (
  <span aria-hidden className={cn("flex size-9 shrink-0 items-center justify-center rounded-full", tone === "destructive" ? "bg-destructive/15 text-destructive" : "bg-primary/20 text-primary")}>
    <FontAwesomeIcon icon={icon} />
  </span>
)
