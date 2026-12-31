import type { InviteRow } from '../components/invites/InvitesTable';

export type InviteAction = 'enable' | 'disable' | 'archive' | 'purge';

/** Which of the chosen invites each action would change. An action with none isn't offered. */
export function inviteActions(invites: Pick<InviteRow, 'id' | 'is_active' | 'is_archived'>[], may: { edit: boolean; revoke: boolean }): Record<InviteAction, number[]> {
  const current = invites.filter((invite) => !invite.is_archived);
  const ids = (list: { id: number }[]) => list.map((invite) => invite.id);
  return {
    enable: may.edit ? ids(current.filter((invite) => !invite.is_active)) : [],
    disable: may.revoke ? ids(current.filter((invite) => invite.is_active)) : [],
    archive: may.revoke ? ids(current) : [],
    purge: may.revoke ? ids(invites.filter((invite) => invite.is_archived)) : [],
  };
}
