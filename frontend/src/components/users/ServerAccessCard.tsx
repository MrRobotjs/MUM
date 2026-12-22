import type { CSSProperties, ReactNode } from 'react';
import { ServiceIcon } from '../services/ServiceIcon';
import { ChangedMark } from '@/components/common/ChangedMark';
import { AccountStack, type ChipAccount } from './AccountChips';

/** One server's card in Edit Users (Library access and Features): the server, its type and the selected accounts on it, then the settings. */
export function ServerAccessCard({ serviceType, serverName, subtitle, accounts, changed, aside, style, children }: {
  serviceType: string;
  serverName: string;
  /** Replaces the service type under the server name. */
  subtitle?: string;
  /** The selected accounts on this server, stacked on the right. */
  accounts: ChipAccount[];
  changed: boolean;
  /** Replaces the account chips on the right, as the results' status does. */
  aside?: ReactNode;
  style?: CSSProperties;
  children: ReactNode;
}) {
  return (
    <div style={style} className="rounded-md border bg-background/60">
      {/* On a narrow screen the accounts wrap under the server instead of being cut off. */}
      <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
        <div className="flex min-w-0 items-center gap-3">
          <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-primary text-primary">
            <ServiceIcon serviceType={serviceType} className={serviceType === 'plex' ? 'text-sm w-4 h-4' : 'text-sm'} />
          </span>
          <div className="min-w-0">
            <p className="flex items-center gap-2 font-semibold leading-tight">{serverName}{changed && <ChangedMark />}</p>
            <p className={subtitle ? 'text-xs text-muted-foreground' : 'text-xs text-muted-foreground capitalize'}>{subtitle || serviceType}</p>
          </div>
        </div>
        {aside ?? (accounts.length > 0 && <AccountStack accounts={accounts} />)}
      </div>
      <div className="space-y-3 rounded-b-md border-t bg-background/80 px-4 py-3">
        {children}
      </div>
    </div>
  );
}
