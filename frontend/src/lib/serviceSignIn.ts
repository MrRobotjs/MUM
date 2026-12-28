import { avatarLink } from './accountAvatar';
import { requestJson } from '../util/apiClient';
import { parseSignIn, type SignInResult } from './authenticator';

// Sign in with a media server login (Plex, Jellyfin, Emby, Audiobookshelf,
// Kavita). The chosen server checks its own username and password; MUM keeps
// neither. Answers are checked before use so a malformed reply never changes
// what the login page or Account Settings offers.

export type SignInServer = { id: number; name: string; type: string; color?: string };
export type SignInMethods = { serviceSignIn: boolean; plex: boolean; servers: SignInServer[]; discord?: boolean; tofa?: boolean };
// avatarUrl: a signed link to the account's picture, or null (accountAvatar.ts).
export type ServiceLink = { serviceUuid: string; serverId: number; serverName: string; serverType: string; serverColor?: string; username: string; canUnlink: boolean; avatarUrl: string | null };
export type ServiceLinks = { links: ServiceLink[]; servers: SignInServer[]; serviceSignIn: boolean };
// Who has to use an authenticator app.
export type AuthenticatorRequirement = 'nobody' | 'administrators' | 'admin_roles' | 'everyone';
// authenticatorsMissing: how many people each choice would ask to set one up.
export type SignInSettings = {
  serviceSignIn: boolean; serviceSignInAdmins: boolean; passwordlessAccounts: number; passwordlessAdmins: number;
  authenticatorRequiredFor: AuthenticatorRequirement; authenticatorsMissing: Record<Exclude<AuthenticatorRequirement, 'nobody'>, number>; ownAuthenticator: boolean;
};

const credentialTypes = ['jellyfin', 'emby', 'audiobookshelf', 'kavita', 'komga', 'romm'];

const record = (value: unknown): Record<string, unknown> | null => (value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : null);
const count = (value: unknown): value is number => Number.isSafeInteger(value) && (value as number) >= 0;

function servers(value: unknown, allowCloud = false): SignInServer[] {
  if (!Array.isArray(value)) throw new Error('Unexpected sign-in server list');
  const seen = new Set<number>();
  return value.map((raw) => {
    const s = record(raw);
    if (!s || !Number.isSafeInteger(s.id) || (s.id as number) < 1 || seen.has(s.id as number) || typeof s.name !== 'string' || !(credentialTypes.includes(s.type as string) || allowCloud && ['plex', 'tofa'].includes(s.type as string)) || (s.color !== undefined && (typeof s.color !== 'string' || !/^#[0-9a-f]{6}$/i.test(s.color)))) {
      throw new Error('Unexpected sign-in server');
    }
    seen.add(s.id as number);
    return { id: s.id as number, name: s.name, type: s.type as string, ...(typeof s.color === 'string' ? {color:s.color} : {}) };
  });
}

export function parseSignInMethods(value: unknown): SignInMethods {
  const v = record(value);
  if (!v || typeof v.service_sign_in !== 'boolean' || typeof v.plex !== 'boolean') throw new Error('Unexpected sign-in methods');
  const list = servers(v.servers);
  // A linked Plex account signs in without the media server switch.
  if (!v.service_sign_in && list.length) throw new Error('Unexpected sign-in methods');
  // Sign in with Discord has its own switch.
  if (typeof v.tofa !== 'boolean' || v.tofa && !v.service_sign_in) throw new Error('Unexpected sign-in methods');
  if (v.discord !== undefined && typeof v.discord !== 'boolean') throw new Error('Unexpected sign-in methods');
  const methods: SignInMethods = { serviceSignIn: v.service_sign_in, plex: v.plex, servers: list };
  if (v.discord === true) methods.discord = true;
  if (v.tofa === true) methods.tofa = true;
  return methods;
}

export function parseServiceLinks(value: unknown): ServiceLinks {
  const v = record(value);
  if (!v || typeof v.service_sign_in !== 'boolean' || !Array.isArray(v.links)) throw new Error('Unexpected linked accounts');
  const links = v.links.map((raw) => {
    const l = record(raw);
    if (!l || typeof l.service_uuid !== 'string' || !/^[0-9a-f-]{36}$/.test(l.service_uuid) || !Number.isSafeInteger(l.server_id) || typeof l.server_name !== 'string' ||
      typeof l.server_type !== 'string' || typeof l.username !== 'string' || typeof l.can_unlink !== 'boolean' || (l.server_color !== undefined && (typeof l.server_color !== 'string' || !/^#[0-9a-f]{6}$/i.test(l.server_color)))) throw new Error('Unexpected linked account');
    return { serviceUuid: l.service_uuid, serverId: l.server_id as number, serverName: l.server_name, serverType: l.server_type, ...(typeof l.server_color === 'string' ? {serverColor:l.server_color} : {}), username: l.username, canUnlink: l.can_unlink, avatarUrl: avatarLink(l.avatar_url, 'service') };
  });
  return { links, servers: servers(v.servers, true), serviceSignIn: v.service_sign_in };
}

export function parseSignInSettings(value: unknown): SignInSettings {
  const v = record(value), missing = record(v?.authenticators_missing), required = v?.authenticator_required_for;
  if (required !== 'nobody' && required !== 'administrators' && required !== 'admin_roles' && required !== 'everyone' || typeof v?.own_authenticator !== 'boolean' ||
    !count(missing?.administrators) || !count(missing.admin_roles) || !count(missing.everyone)) throw new Error('Unexpected sign-in settings');
  if (typeof v.service_sign_in !== 'boolean' || typeof v.service_sign_in_admins !== 'boolean' || !count(v.passwordless_accounts) || !count(v.passwordless_admins)) {
    throw new Error('Unexpected sign-in settings');
  }
  return {
    serviceSignIn: v.service_sign_in, serviceSignInAdmins: v.service_sign_in_admins, passwordlessAccounts: v.passwordless_accounts, passwordlessAdmins: v.passwordless_admins,
    authenticatorRequiredFor: required, authenticatorsMissing: { administrators: missing.administrators, admin_roles: missing.admin_roles, everyone: missing.everyone }, ownAuthenticator: v.own_authenticator,
  };
}

// The accounts the sign-in warnings count: no MUM password, so a media server
// login is their only way in. avatarUrl as in ServiceLink.
export type PasswordlessAccount = { uuid: string; username: string; email: string | null; isAdmin: boolean; avatarUrl: string | null; servers: { name: string; serviceType: string }[] };

export function parsePasswordlessAccounts(value: unknown): PasswordlessAccount[] {
  const v = record(value);
  if (!v || !Array.isArray(v.accounts)) throw new Error('Unexpected account list');
  const seen = new Set<string>();
  return v.accounts.map((raw) => {
    const a = record(raw);
    if (!a || typeof a.uuid !== 'string' || !a.uuid || seen.has(a.uuid) || typeof a.username !== 'string' || !(a.email === null || typeof a.email === 'string') ||
      typeof a.is_admin !== 'boolean' || !Array.isArray(a.servers)) throw new Error('Unexpected account');
    seen.add(a.uuid);
    const list = a.servers.map((item) => {
      const s = record(item);
      if (!s || typeof s.name !== 'string' || typeof s.service_type !== 'string') throw new Error('Unexpected account server');
      return { name: s.name, serviceType: s.service_type };
    });
    return { uuid: a.uuid, username: a.username, email: a.email as string | null, isAdmin: a.is_admin, avatarUrl: a.avatar_url === null ? null : avatarLink(a.avatar_url, 'service'), servers: list };
  });
}

export async function getPasswordlessAccounts(): Promise<PasswordlessAccount[]> {
  const { data } = await requestJson<{ data?: unknown }>('/api/settings/sign-in/passwordless');
  return parsePasswordlessAccounts(data);
}

export async function getSignInMethods(): Promise<SignInMethods> {
  const { data } = await requestJson<{ data?: unknown }>('/api/auth/methods', { retryAuthentication: false });
  return parseSignInMethods(data);
}

// serviceSignIn signs in with a server's own login.
export async function serviceSignIn(serverId: number, username: string, password: string, remember: boolean): Promise<SignInResult> {
  const { data } = await requestJson<{ data?: unknown }>('/api/auth/service', {
    method: 'POST',
    body: JSON.stringify({ server_id: serverId, username, password, remember }),
    retryAuthentication: false,
  });
  return parseSignIn(data);
}

// Jellyfin Quick Connect: the server gives a code to approve in a Jellyfin app
// where the user is signed in; this browser then checks until it is approved.
export type QuickConnectStart = { id: string; code: string; expiresAt: string };
export type QuickConnectCheck = { status: 'pending' } | SignInResult;

const uuid = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value);

export async function startQuickConnect(serverId: number, remember: boolean): Promise<QuickConnectStart> {
  const { data } = await requestJson<{ data?: { id?: unknown; status?: unknown; code?: unknown; expires_at?: unknown } }>('/api/auth/quick-connect', {
    method: 'POST',
    body: JSON.stringify({ server_id: serverId, remember }),
    retryAuthentication: false,
  });
  if (!uuid(data?.id) || data?.status !== 'pending' || typeof data.code !== 'string' || !/^[0-9A-Za-z]{1,32}$/.test(data.code) ||
    typeof data.expires_at !== 'string' || !Number.isFinite(Date.parse(data.expires_at))) {
    throw new Error('Quick Connect returned an unexpected answer');
  }
  return { id: data.id, code: data.code, expiresAt: data.expires_at };
}

export async function checkQuickConnect(id: string): Promise<QuickConnectCheck> {
  if (!uuid(id)) throw new Error('Invalid Quick Connect sign-in');
  const { data } = await requestJson<{ data?: { id?: unknown; status?: unknown; access_token?: unknown } }>(`/api/auth/quick-connect/${id}/poll`, {
    method: 'POST',
    body: '{}',
    retryAuthentication: false,
  });
  if (data?.id !== id) throw new Error('Quick Connect returned an unexpected answer');
  if (data.status === 'pending') return { status: 'pending' };
  if (data.status === 'signed_in' || data.status === 'code_required') return parseSignIn(data);
  throw new Error('Quick Connect returned an unexpected answer');
}

export async function getServiceLinks(): Promise<ServiceLinks> {
  const { data } = await requestJson<{ data?: unknown }>('/api/account/service-links');
  return parseServiceLinks(data);
}

export async function linkServiceAccount(serverId: number, username: string, password: string): Promise<void> {
  await requestJson('/api/account/service-links', { method: 'POST', body: JSON.stringify({ server_id: serverId, username, password }) });
}

export async function unlinkServiceAccount(serviceUuid: string): Promise<void> {
  if (!/^[0-9a-f-]{36}$/.test(serviceUuid)) throw new Error('Invalid linked account');
  await requestJson(`/api/account/service-links/${serviceUuid}`, { method: 'DELETE' });
}

export async function getSignInSettings(): Promise<SignInSettings> {
  const { data } = await requestJson<{ data?: unknown }>('/api/settings/sign-in');
  return parseSignInSettings(data);
}

export async function saveSignInSettings(serviceSignIn: boolean, serviceSignInAdmins: boolean, authenticatorFor: AuthenticatorRequirement): Promise<SignInSettings> {
  const { data } = await requestJson<{ data?: unknown }>('/api/settings/sign-in', {
    method: 'PUT',
    body: JSON.stringify({ service_sign_in: serviceSignIn, service_sign_in_admins: serviceSignInAdmins, authenticator_required_for: authenticatorFor }),
  });
  return parseSignInSettings(data);
}
