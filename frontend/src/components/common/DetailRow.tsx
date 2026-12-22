import type { ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { cn } from '@/lib/utils';

/** One labelled detail on a card: a coloured icon, a small capital label and its value. */
export function DetailRow({ icon, iconClassName, label, title, valueClassName, children }: {
  icon: IconDefinition;
  iconClassName?: string;
  label: string;
  title?: string;
  valueClassName?: string;
  children: ReactNode;
}) {
  return (
    <div className="flex items-center gap-1.5 overflow-hidden" title={title}>
      <FontAwesomeIcon icon={icon} className={cn('h-3 w-3 shrink-0', iconClassName)} />
      <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">{label}</span>
      <span className={cn('truncate', valueClassName)}>{children}</span>
    </div>
  );
}
