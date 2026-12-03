import { requestJson } from '../util/apiClient';
import { getAccessToken } from '../store/authStore';

// A person's linked Plex account as an administrator sees it on their
// profile. last_sign_in: disconnecting would leave them no working way to sign
// in, so the confirmation warns about it.
export type AdminPlexConnection = Readonly<{
  actor_uuid: string;
  user_uuid: string;
  connection: Readonly<{ id: string; account_id: string; username: string; verified_at: string }> | null;
  last_sign_in: boolean;
}>;

const uuid = (v: unknown): v is string => typeof v === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(v);
const text = (v: unknown): v is string => typeof v === 'string' && v.length > 0 && v.length <= 255 && !/[\u0000-\u001f\u007f]/.test(v);
const tokens = new WeakMap<AdminPlexConnection, string>();

export function parseAdminPlexConnection(value: unknown, actor: string, user: string): AdminPlexConnection {
  const p = value as Record<string, unknown> | null;
  const c = p?.connection as Record<string, unknown> | null | undefined;
  if (!p || p.actor_uuid !== actor || p.user_uuid !== user || typeof p.last_sign_in !== 'boolean' ||
      c !== null && !(c && uuid(c.id) && typeof c.account_id === 'string' && /^[1-9][0-9]{0,19}$/.test(c.account_id) && text(c.username) && typeof c.verified_at === 'string')) {
    throw Error('Plex sign-in details are unavailable. Refresh.');
  }
  return Object.freeze({ actor_uuid: actor, user_uuid: user, last_sign_in: p.last_sign_in,
    connection: c ? Object.freeze({ id: c.id as string, account_id: c.account_id as string, username: c.username as string, verified_at: c.verified_at as string }) : null });
}

export async function readAdminPlexConnection(actor: string, user: string): Promise<AdminPlexConnection> {
  const token = getAccessToken();
  if (!token || !uuid(actor) || !uuid(user)) throw Error('Invalid profile selection.');
  const { data } = await requestJson<{ data: unknown }>(`/api/users/${user}/plex-connection`, { retryAuthentication: false });
  if (token !== getAccessToken()) throw Error('The session changed. Refresh.');
  const view = parseAdminPlexConnection(data, actor, user);
  tokens.set(view, token);
  return view;
}

// Disconnects the link that was shown. The confirmation showed the
// last-sign-in warning when it applied, so it is acknowledged.
export async function disconnectAdminPlex(view: AdminPlexConnection): Promise<void> {
  const token = tokens.get(view);
  if (!view.connection || !token || token !== getAccessToken()) throw Error('Read the current Plex sign-in first.');
  tokens.delete(view);
  await requestJson(`/api/users/${view.user_uuid}/plex-connection/disconnect`, { method: 'POST', retryAuthentication: false,
    body: JSON.stringify({ expected_connection_id: view.connection.id, acknowledge_last_sign_in: view.last_sign_in }) });
}
