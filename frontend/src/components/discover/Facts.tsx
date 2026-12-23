import type { ReactNode } from 'react'

/** One line in the facts panel beside a title or album. */
export const Fact = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="flex justify-between gap-4 px-4 py-2.5">
    <span className="font-semibold whitespace-nowrap">{label}</span>
    <span className="min-w-0 text-right text-muted-foreground wrap-break-word">{children}</span>
  </div>
)

/** A fact that needs the panel's whole width. */
export const FactSection = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="space-y-2 px-4 py-3">
    <p className="font-semibold">{label}</p>
    {children}
  </div>
)
