import { faClock } from '@fortawesome/free-solid-svg-icons';
import { Badge } from '../common/Badge';
import { invitationPending } from '../../lib/accessState';
import type { AccessState } from '../../lib/profileMetadata';

type Account = { access_state?: AccessState | null; server_nickname?: string | null };

export function PendingBadge({ account }: { account: Account & { servers?: Account[] } }) {
  const pending = (account.servers?.length ? account.servers : [account])
    .filter(item => invitationPending(item.access_state));
  if (!pending.length) return null;
  const servers = pending.map(item => item.server_nickname).filter(Boolean).join(', ');
  const title = `Waiting for the user to accept ${servers ? 'access to ' + servers : 'their server invitation'}. The status updates after sync.`;
  return <Badge color="bg-amber-600" icon={faClock} hover={false} title={title}>Pending</Badge>;
}
