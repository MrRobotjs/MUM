import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { Button } from '../ui/button';
import { cn } from '@/lib/utils';

type ViewButton = { id: string; label: string; icon: IconDefinition };

/** The ways to look at a list, side by side, with the chosen one pressed. */
export function ViewButtons({ label, views, view, onChange, className }: { label: string; views: readonly ViewButton[]; view: string; onChange: (view: string) => void; className?: string }) {
  return (
    <div role="group" aria-label={label} className={cn('inline-flex shrink-0 gap-0.5 rounded-lg border bg-surface p-0.5', className)}>
      {views.map(option => (
        <Button key={option.id} type="button" size="icon-sm" variant={view === option.id ? 'secondary' : 'ghost'} aria-pressed={view === option.id} aria-label={option.label} title={option.label} onClick={() => onChange(option.id)}>
          <FontAwesomeIcon icon={option.icon} />
        </Button>
      ))}
    </div>
  );
}
