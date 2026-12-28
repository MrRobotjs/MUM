import { requestJson } from '../util/apiClient';
import { clearAccessToken, getAccessToken } from '../store/authStore';
import { errorCode, parseSignIn } from './authenticator';
import { addressReach } from './publicAddress';
import { onConnectionChange, subscribeToChannel } from './realtimeSocket';

// Approving a sign-in on a phone, in place of the authenticator app's code.
// The computer shows a QR code and then a number; the phone picks that number.

const record = (value: unknown): Record<string, unknown> | null => (value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : null);
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const isId = (value: unknown): value is string => typeof value === 'string' && uuidPattern.test(value);
const isNumber = (value: unknown): value is number => Number.isSafeInteger(value) && (value as number) >= 10 && (value as number) <= 99;
const text = (value: unknown): string | null => (typeof value === 'string' && value ? value : null);
const unexpected = () => new Error('Unexpected answer about approving a sign-in');

export const APPROVE_PATH = '/approve';
export const PHONE_TEST_PATH = '/reach';

const thisComputer = (address: string) => {
  const host = new URL(address).hostname.toLowerCase();
  return host === 'localhost' || host.endsWith('.localhost') || host.startsWith('127.') || host === '[::1]' || host === '0.0.0.0';
};

/** The address a phone opens MUM at: the Public Address, or the one this page is open on. Null when only this computer can open it. */
export function phoneAddress(publicAddress: string, origin: string): string | null {
  for (const address of [publicAddress, origin]) {
    if (addressReach(address) !== null && !thisComputer(address)) return address.replace(/\/+$/, '');
  }
  return null;
}

/** What to know about the address before scanning. */
export const phoneAddressNote = (address: string): string =>
  addressReach(address) === 'local' ? 'Your phone needs to be on the same network as MUM.' : 'Phone can’t open it? Enter the code instead.';

/** The id after # in the address a QR code opened. */
export const idFromHash = (hash: string): string | null => {
  const id = hash.replace(/^#/, '');
  return isId(id) ? id : null;
};

// On the computer that is signing in.

/** Asks the phone. Null when it can't be asked now, and only the code works. */
export async function startApproval(): Promise<{ id: string; publicAddress: string } | null> {
  try {
    const v = record((await requestJson<{ data?: unknown }>('/api/auth/code/approval', { method: 'POST', body: '{}', retryAuthentication: false })).data);
    if (!v || !isId(v.id) || typeof v.public_address !== 'string') throw unexpected();
    return { id: v.id, publicAddress: v.public_address };
  } catch (error) {
    if (errorCode(error)) return null;
    throw error;
  }
}

export type ApprovalStatus = { status: 'waiting' | 'stopped' | 'expired' | 'ended' } | { status: 'opened'; number: number; secondsLeft: number } | { status: 'signed_in'; accessToken: string };

export async function checkApproval(): Promise<ApprovalStatus> {
  let v: Record<string, unknown> | null;
  try {
    v = record((await requestJson<{ data?: unknown }>('/api/auth/code/approval/check', { method: 'POST', body: '{}', retryAuthentication: false })).data);
  } catch (error) {
    if (errorCode(error) === 'CODE_CHECK_ENDED') return { status: 'ended' };
    throw error;
  }
  if (v?.status === 'waiting' || v?.status === 'stopped' || v?.status === 'expired') return { status: v.status };
  if (v?.status === 'opened' && isNumber(v.number) && Number.isSafeInteger(v.seconds_left)) return { status: 'opened', number: v.number, secondsLeft: v.seconds_left as number };
  if (v?.status === 'signed_in') {
    const result = parseSignIn(v);
    if (result.status === 'signed_in') return result;
  }
  throw unexpected();
}

// On the phone.

export type SignInToApprove = { id: string; userAgent: string | null; ip: string | null; sameNetwork: boolean; createdAt: string; numbers: number[] };

/** The ids of your own sign-ins that wait for approval, the newest first. */
export async function waitingSignIns(): Promise<string[]> {
  const list = record((await requestJson<{ data?: unknown }>('/api/account/sign-ins')).data)?.sign_ins;
  if (!Array.isArray(list)) throw unexpected();
  return list.map((item) => {
    const id = record(item)?.id;
    if (!isId(id)) throw unexpected();
    return id;
  });
}

const answer = async (id: string, action: 'open' | 'approve' | 'stop', body: object) =>
  record((await requestJson<{ data?: unknown }>(`/api/account/sign-ins/${encodeURIComponent(id)}/${action}`, { method: 'POST', body: JSON.stringify(body) })).data);

export async function openSignIn(id: string): Promise<SignInToApprove> {
  const v = await answer(id, 'open', {});
  if (!v || v.id !== id || typeof v.same_network !== 'boolean' || typeof v.created_at !== 'string' || !Array.isArray(v.numbers) || v.numbers.length !== 3 || !v.numbers.every(isNumber)) throw unexpected();
  return { id, userAgent: text(v.user_agent), ip: text(v.ip_address), sameNetwork: v.same_network, createdAt: v.created_at, numbers: v.numbers };
}

/** Whether it was approved; a wrong number stops the sign-in. */
export async function approveSignIn(id: string, number: number): Promise<boolean> {
  const status = (await answer(id, 'approve', { number }))?.status;
  if (status !== 'approved' && status !== 'stopped') throw unexpected();
  return status === 'approved';
}

export const stopSignIn = async (id: string): Promise<void> => { await answer(id, 'stop', {}); };

/** Calls back when a sign-in may be waiting. */
export function watchSignIns(user: string, changed: () => void): () => void {
  if (!getAccessToken() || !uuidPattern.test(user)) return () => {};
  const channel = `sign_ins.${user}`;
  const connection = onConnectionChange((connected) => { if (connected) changed(); });
  const unsubscribe = subscribeToChannel(channel, (event) => { if (event.channel === channel && event.type === 'SignInApprovalsChanged') changed(); });
  return () => { unsubscribe(); connection(); };
}

/** Signs this device out, to sign in again with a code or another account. */
export async function signOutHere(): Promise<void> {
  try { await requestJson('/api/auth/logout', { method: 'POST', body: '{}', retryAuthentication: false }); } finally { clearAccessToken(); }
}

// Test with your phone, in Network settings.

export async function startPhoneTest(): Promise<{ id: string; publicAddress: string }> {
  const v = record((await requestJson<{ data?: unknown }>('/api/settings/network/phone-test', { method: 'POST', body: '{}' })).data);
  if (!v || !isId(v.id) || typeof v.public_address !== 'string') throw new Error('Unexpected answer about the test');
  return { id: v.id, publicAddress: v.public_address };
}

/** Whether a phone opened the page. */
export const phoneTestReached = async (id: string): Promise<boolean> =>
  text(record((await requestJson<{ data?: unknown }>(`/api/settings/network/phone-test/${encodeURIComponent(id)}`)).data)?.reached_at) !== null;

export const reportPhoneTest = async (id: string): Promise<void> => {
  await requestJson(`/api/auth/phone-test/${encodeURIComponent(id)}`, { method: 'POST', body: '{}', retryAuthentication: false });
};
