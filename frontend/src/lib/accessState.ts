import type { AccessState } from './profileMetadata';

// How a server account's disabled state reads on screen.
export const accessStateLabel: Record<AccessState, string> = {
  disabled: 'Access disabled',
  reenable_pending: 'Re-invited',
  review: 'Access needs review',
};

export const accessStateTitle: Record<AccessState, string> = {
  disabled: 'MUM disabled this account\'s access to the server. Re-enable it from Edit.',
  reenable_pending: 'A new invitation was sent. The account stays disabled until it is accepted.',
  review: 'The server no longer matches what MUM did. Check the account before re-enabling it.',
};
