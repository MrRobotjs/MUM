import type { AccessState } from './profileMetadata';

export const invitationPending = (state?: AccessState | null) =>
  state === 'invitation_pending' || state === 'reenable_pending';

export const accessStateLabel: Record<AccessState, string> = {
  invitation_pending: 'Pending',
  disabled: 'Access disabled',
  reenable_pending: 'Re-invited',
  review: 'Access needs review',
};

export const accessStateTitle: Record<AccessState, string> = {
  invitation_pending: 'Waiting for the user to accept their server invitation. The status updates after the next sync.',
  disabled: 'MUM disabled this account\'s access to the server. Re-enable it from Edit.',
  reenable_pending: 'A new invitation was sent. Tofa emails an address at most once a day, so it can arrive up to a day later. The account stays disabled until it is accepted.',
  review: 'The server no longer matches what MUM did. Check the account before re-enabling it.',
};
