import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A part of the Home page under its heading, with a link beside it to the page that has everything. */
export const HomeSection = ({ title, more, className, children }: { title: string; more?: ReactNode; className?: string; children: ReactNode }) => (
  <section className={cn('min-w-0 space-y-3', className)} aria-label={title}>
    <div className="flex items-center justify-between gap-3">
      <h2 className="text-lg font-semibold">{title}</h2>
      {more}
    </div>
    {children}
  </section>
)

export const seeAllClass = 'shrink-0 text-sm text-primary hover:underline'
