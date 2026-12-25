import * as React from "react"

import { cn } from "@/lib/utils"

// Safari on iPhone draws its own date and time boxes wider than the space
// they are given; without its appearance they keep to the width set here.
const DATE_TYPES = ["date", "datetime-local", "month", "time", "week"]

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  return (
    <input
      type={type}
      data-slot="input"
      className={cn(
        "file:text-foreground placeholder:text-muted-foreground selection:bg-primary selection:text-primary-foreground dark:bg-input/30 border-input h-9 w-full min-w-0 rounded-md border bg-transparent px-3 py-1 text-base shadow-xs transition-[color,box-shadow] outline-none file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 md:text-sm",
        "focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px]",
        "aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive",
        type && DATE_TYPES.includes(type) && "appearance-none",
        className
      )}
      {...props}
    />
  )
}

export { Input }
