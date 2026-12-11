import { requestJson } from '../util/apiClient';

const uuid = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value);

export async function startTofaSignIn(remember: boolean, link = false) {
  const { data } = await requestJson<{ data?: { id?: unknown; status?: unknown; user_code?: unknown; verification_uri?: unknown; expires_at?: unknown; interval?: unknown } }>('/api/auth/tofa', {
    method: 'POST', body: JSON.stringify(link ? { link: true } : { remember }), retryAuthentication: false,
  });
  if (!uuid(data?.id) || data.status !== 'pending' || typeof data.user_code !== 'string' || !/^[A-Za-z0-9-]{1,64}$/.test(data.user_code) || data.verification_uri !== 'https://app.tofa.tv/link' || typeof data.expires_at !== 'string' || !Number.isFinite(Date.parse(data.expires_at)) || !Number.isSafeInteger(data.interval) || (data.interval as number) < 1 || (data.interval as number) > 300) throw new Error('Tofa sign-in returned an unexpected answer');
  return { id: data.id, code: data.user_code, verificationUrl: data.verification_uri, expiresAt: data.expires_at, interval: data.interval as number };
}

export async function checkTofaLink(id: string): Promise<'pending' | 'linked'> {
  if (!uuid(id)) throw new Error('Invalid Tofa authorization');
  const { data } = await requestJson<{ data?: { id?: unknown; status?: unknown } }>(`/api/auth/tofa/${id}/poll`, { method: 'POST', body: '{}', retryAuthentication: false });
  if (data?.id !== id || (data.status !== 'pending' && data.status !== 'linked')) throw new Error('Tofa linking returned an unexpected answer');
  return data.status;
}

export async function checkTofaSignIn(id: string): Promise<{ status: 'pending' } | { status: 'signed_in'; accessToken: string }> {
  if (!uuid(id)) throw new Error('Invalid Tofa sign-in');
  const { data } = await requestJson<{ data?: { id?: unknown; status?: unknown; access_token?: unknown } }>(`/api/auth/tofa/${id}/poll`, { method: 'POST', body: '{}', retryAuthentication: false });
  if (data?.id !== id) throw new Error('Tofa sign-in returned an unexpected answer');
  if (data.status === 'pending') return { status: 'pending' };
  if (data.status === 'signed_in' && typeof data.access_token === 'string' && data.access_token.length === 43) return { status: 'signed_in', accessToken: data.access_token };
  throw new Error('Tofa sign-in returned an unexpected answer');
}

export async function cancelTofaSignIn(id: string): Promise<void> {
  if (!uuid(id)) throw new Error('Invalid Tofa sign-in');
  await requestJson(`/api/auth/tofa/${id}/cancel`, { method: 'POST', body: '{}', retryAuthentication: false });
}
