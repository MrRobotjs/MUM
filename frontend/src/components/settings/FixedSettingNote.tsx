import type { ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faLock } from '@fortawesome/free-solid-svg-icons';

/** Under a setting that is set where MUM is started, so it can't be changed on the page. */
export const FixedSettingNote = ({ children }: { children: ReactNode }) => (
  <p className="flex items-start gap-1.5 text-xs text-muted-foreground">
    <FontAwesomeIcon icon={faLock} className="mt-0.5 size-3" aria-hidden="true" />
    <span>{children}</span>
  </p>
);

/** Names what sets the value: an environment variable or a start option. */
export const FixedBy = ({ source }: { source: string }) => (
  <FixedSettingNote>Set by <code className="font-mono text-foreground">{source}</code> where MUM is started, so it can’t be changed here.</FixedSettingNote>
);
