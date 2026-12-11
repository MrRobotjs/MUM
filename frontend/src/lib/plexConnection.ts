import { requestJson } from '../util/apiClient';

export type PersonalProfile = { uuid: string; username: string; display_name: string; email: string | null; user_type: string; has_password: boolean; force_password_change: boolean; last_login_at: string | null; plex_authorization_enabled: boolean; profile_changes_available: false; password_change_available: boolean; email_change_available: boolean; profile_revision: number; email_verified: false; initial_credentials_available?: boolean };
export type PlexChallenge = { id: string; status: 'pending' | 'verified'; expires_at: string; revision: number; authorization_url?: string; account?: {id: string; username: string} };
const uuid = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value);
const accountID = (value: unknown): value is string => typeof value === 'string' && /^[1-9][0-9]{0,18}$/.test(value) && BigInt(value)<=9223372036854775807n;
export function plexAuthorizationURL(value: unknown): string {
 if (typeof value !== 'string') throw new Error('Invalid Plex authorization destination');
 const url = new URL(value);
 if (url.origin !== 'https://app.plex.tv' || url.pathname !== '/auth' || url.search || url.username || url.password || !url.hash.startsWith('#?')) throw new Error('Invalid Plex authorization destination');
 const params = new URLSearchParams(url.hash.slice(2));
 const keys = [...params.keys()].sort();
 if (keys.join(',') !== ['clientID','code','context[device][product]'].sort().join(',') || !uuid(params.get('clientID')) || !/^[a-zA-Z0-9_-]{16,128}$/.test(params.get('code') ?? '') || params.get('context[device][product]') !== 'MUM') throw new Error('Invalid Plex authorization destination');
 return url.href;
}
export async function fetchPersonalProfile(): Promise<PersonalProfile> {
 const {data:p} = await requestJson<{data:PersonalProfile}>('/api/account/profile');
 if (!p || !uuid(p.uuid) || typeof p.username !== 'string' || !['owner','local'].includes(p.user_type) || typeof p.plex_authorization_enabled !== 'boolean' || p.profile_changes_available !== false || typeof p.password_change_available !== 'boolean' || typeof p.email_change_available !== 'boolean' || !Number.isSafeInteger(p.profile_revision) || p.profile_revision<1 || p.email_verified!==false || typeof p.has_password !== 'boolean' || typeof p.force_password_change !== 'boolean' || p.email !== null && typeof p.email !== 'string' || p.last_login_at !== null && typeof p.last_login_at !== 'string' || p.initial_credentials_available !== undefined && typeof p.initial_credentials_available !== 'boolean' || typeof p.display_name !== 'string') throw new Error('Invalid personal profile');
 return p;
}
function challenge(value: unknown, expected?: string): PlexChallenge {
 const c = value as PlexChallenge;
 if (!c || !uuid(c.id) || expected !== undefined && c.id !== expected || !['pending','verified'].includes(c.status) || !Number.isSafeInteger(c.revision) || c.revision < 1 || typeof c.expires_at!=='string' || !Number.isFinite(Date.parse(c.expires_at))) throw new Error('Invalid Plex authorization');
 const result: PlexChallenge = {id:c.id,status:c.status,expires_at:c.expires_at,revision:c.revision};
 if (c.authorization_url !== undefined) result.authorization_url = plexAuthorizationURL(c.authorization_url);
 if (c.status === 'verified') {
  if (!c.account || !accountID(c.account.id) || typeof c.account.username !== 'string' || !c.account.username) throw new Error('Invalid Plex account preview');
  result.account = {id:c.account.id,username:c.account.username};
 }
 return result;
}

export async function startPlexAccountLink(): Promise<PlexChallenge> {
 const response = await requestJson<{data:unknown}>('/api/plex/authorizations', {method:'POST', body:'{}'});
 const result = challenge(response.data);
 if (result.status !== 'pending' || !result.authorization_url) throw new Error('Invalid Plex authorization');
 return result;
}
export async function pollPlexAccountLink(attempt:PlexChallenge): Promise<PlexChallenge> {
 const response = await requestJson<{data:unknown}>(`/api/plex/authorizations/${attempt.id}/poll`, {method:'POST', body:'{}'});
 const result = challenge(response.data, attempt.id);
 if (result.revision < attempt.revision || Date.parse(result.expires_at) > Date.parse(attempt.expires_at)) throw new Error('Plex authorization changed unexpectedly');
 return result;
}
export async function confirmPlexAccountLink(attempt:PlexChallenge): Promise<void> {
 if (attempt.status !== 'verified' || !attempt.account) throw new Error('Plex account has not been verified');
 const response = await requestJson<{data:{account_id?:unknown;linked?:unknown}}>(`/api/plex/authorizations/${attempt.id}/confirm`, {method:'POST', body:JSON.stringify({expected_account_id:attempt.account.id})});
 if (response.data?.account_id !== attempt.account.id || !Number.isSafeInteger(response.data.linked) || (response.data.linked as number) < 0) throw new Error('Unexpected Plex account confirmation');
}
