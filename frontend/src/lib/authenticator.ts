import { requestJson, ApiError } from '../util/apiClient';

// The authenticator app: a second step after any kind of sign-in. MUM asks for
// the 6-digit code the person's app shows, or one of their recovery codes.

const record = (value: unknown): Record<string, unknown> | null => (value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : null);
const dateText = (value: unknown): value is string => typeof value === 'string' && Number.isFinite(Date.parse(value));

// How an accepted sign-in goes on: signed in, the code comes first, or the
// person has to set an authenticator app up first.
export type SignInResult = { status: 'signed_in'; accessToken: string } | { status: 'code_required' } | { status: 'set_up_required' };

// parseSignIn reads the answer of every kind of finished sign-in.
export function parseSignIn(value: unknown): SignInResult {
  const v = record(value);
  if (v?.code_required === true && v.access_token === undefined) return { status: v.set_up_required === true ? 'set_up_required' : 'code_required' };
  if (typeof v?.access_token === 'string' && v.access_token.length === 43) return { status: 'signed_in', accessToken: v.access_token };
  throw new Error('Sign-in response did not include an access token');
}

// enterSignInCode finishes the sign-in this browser started.
export async function enterSignInCode(code: string): Promise<string> {
  const { data } = await requestJson<{ data?: unknown }>('/api/auth/code', { method: 'POST', body: JSON.stringify({ code }), retryAuthentication: false });
  const result = parseSignIn(data);
  if (result.status !== 'signed_in') throw new Error('Sign-in response did not include an access token');
  return result.accessToken;
}

export function errorCode(error: unknown): string {
  const code = error instanceof ApiError ? record(record(error.payload)?.error)?.code : undefined;
  return typeof code === 'string' ? code : '';
}

export const wrongCodeText = 'That code didn’t work. Codes change every 30 seconds, so try the newest one. If it keeps happening, check that your phone sets its time automatically.';
export const wrongRecoveryCodeText = 'That recovery code didn’t work. Each works once, and making new ones stops the earlier ones.';

// codeProblem says what went wrong with an entered code.
export function codeProblem(error: unknown, recovery = false): string {
  switch (errorCode(error)) {
    case 'CODE_INVALID': return recovery ? wrongRecoveryCodeText : wrongCodeText;
    case 'CURRENT_PASSWORD_INVALID': return 'That password isn’t right. It’s your MUM password, not the one for your media server.';
    case 'CODES_WAITING': return 'Too many wrong codes. Wait at least 15 minutes, then try again.';
    case 'AUTHENTICATOR_KEY_MISSING': return 'MUM can’t check codes right now. Tell the person who runs it that authenticator.key is missing from its data folder.';
    default: return error instanceof Error && error.message ? error.message : 'Something went wrong. Try again.';
  }
}

// confirmWith: how the person shows who they are before setting it up.
export type Authenticator = { enabled: boolean; enabledAt: string | null; recoveryCodes: number; confirmWith: 'password' | 'recent_sign_in' | 'nothing'; required: boolean };

export function parseAuthenticator(value: unknown): Authenticator {
  const v = record(value);
  if (!v || typeof v.required !== 'boolean' || typeof v.enabled !== 'boolean' || v.enabled !== dateText(v.enabled_at) || !Number.isSafeInteger(v.recovery_codes_left) || (v.recovery_codes_left as number) < 0 ||
    v.confirm_with !== 'password' && v.confirm_with !== 'recent_sign_in' && v.confirm_with !== 'nothing') throw new Error('Unexpected authenticator app answer');
  return { enabled: v.enabled, enabledAt: v.enabled ? v.enabled_at as string : null, recoveryCodes: v.recovery_codes_left as number, confirmWith: v.confirm_with, required: v.required };
}

export async function getAuthenticator(): Promise<Authenticator> {
  const { data } = await requestJson<{ data?: unknown }>('/api/account/authenticator');
  return parseAuthenticator(data);
}

export type AuthenticatorSetup = { secret: string; address: string };
export type AuthenticatorConfirmation = { current_password: string } | { verification: { server_id: number; username: string; password: string } } | Record<string, never>;

export async function startAuthenticatorSetup(confirmation: AuthenticatorConfirmation): Promise<AuthenticatorSetup> {
  const { data } = await requestJson<{ data?: unknown }>('/api/account/authenticator/set-up', { method: 'POST', body: JSON.stringify(confirmation) });
  return parseSetup(data);
}

function parseSetup(value: unknown): AuthenticatorSetup {
  const v = record(value);
  if (!v || typeof v.secret !== 'string' || !/^[A-Z2-7]{32}$/.test(v.secret) || typeof v.address !== 'string' || !v.address.startsWith('otpauth://totp/')) throw new Error('Unexpected authenticator app answer');
  return { secret: v.secret, address: v.address };
}

function recoveryCodes(value: unknown): string[] {
  const codes = record(value)?.recovery_codes;
  if (!Array.isArray(codes) || !codes.length || !codes.every((code) => typeof code === 'string' && /^[0-9a-z]{4}-[0-9a-z]{4}$/.test(code))) throw new Error('Unexpected recovery codes');
  return codes;
}

const sendCode = async (action: string, code: string) => (await requestJson<{ data?: unknown }>(`/api/account/authenticator/${action}`, { method: 'POST', body: JSON.stringify({ code }) })).data;

export const turnOnAuthenticator = async (code: string): Promise<string[]> => recoveryCodes(await sendCode('turn-on', code));
export const makeRecoveryCodes = async (code: string): Promise<string[]> => recoveryCodes(await sendCode('recovery-codes', code));
/** Whether it signed you out: someone who has to use one sets it up again at the next sign-in. */
export const turnOffAuthenticator = async (code: string): Promise<boolean> => record(await sendCode('turn-off', code))?.signed_out === true;

// While signing in, for someone who has to use one and has none.
// MUM may ask for the MUM password first (PASSWORD_NEEDED).
export async function setUpAtSignIn(password?: string): Promise<AuthenticatorSetup> {
  return parseSetup((await requestJson<{ data?: unknown }>('/api/auth/code/set-up', { method: 'POST', body: JSON.stringify(password ? { current_password: password } : {}), retryAuthentication: false })).data);
}

export async function turnOnAtSignIn(code: string): Promise<{ accessToken: string; codes: string[] }> {
  const { data } = await requestJson<{ data?: unknown }>('/api/auth/code/set-up/turn-on', { method: 'POST', body: JSON.stringify({ code }), retryAuthentication: false });
  const result = parseSignIn(data);
  if (result.status !== 'signed_in') throw new Error('Sign-in response did not include an access token');
  return { accessToken: result.accessToken, codes: recoveryCodes(data) };
}

// What the owner sees and changes for someone else.
export async function getUserAuthenticator(user: string): Promise<{ enabled: boolean; enabledAt: string | null }> {
  const { data } = await requestJson<{ data?: unknown }>(`/api/users/${encodeURIComponent(user)}/authenticator`);
  const v = record(data);
  if (!v || typeof v.enabled !== 'boolean' || v.enabled !== dateText(v.enabled_at)) throw new Error('Unexpected authenticator app answer');
  return { enabled: v.enabled, enabledAt: v.enabled ? v.enabled_at as string : null };
}

export async function turnOffUserAuthenticator(user: string, password: string): Promise<void> {
  await requestJson(`/api/users/${encodeURIComponent(user)}/authenticator/turn-off`, { method: 'POST', body: JSON.stringify({ current_owner_password: password }) });
}
