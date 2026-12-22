import { badgeTintClasses, badgeTintVariables } from '../common/Badge';
import { ServiceIcon } from '../services/ServiceIcon';
import { getServicePalette } from '@/config/mediaServiceMetadata';
import { cn } from '@/lib/utils';

/**
 * A server's service icon in a circle tinted and bordered like its badges.
 * A server's own colour applies when an ancestor carries its serverColorStyle.
 * className sizes the circle; iconClassName sizes the icon, since some
 * service icons (Plex) carry their own large size.
 */
export function ServerIcon({ serviceType, className, iconClassName }: { serviceType: string; className?: string; iconClassName?: string }) {
  return (
    <span
      style={{ ...badgeTintVariables(getServicePalette(serviceType).avatar), backgroundColor: 'var(--badge-bg)', borderColor: 'var(--badge-border)', color: 'var(--badge-text)' }}
      className={cn('flex shrink-0 items-center justify-center rounded-full border', badgeTintClasses, className)}
    >
      <ServiceIcon serviceType={serviceType} className={iconClassName} />
    </span>
  );
}
