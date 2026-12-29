import useSWR from 'swr';
import { useAuth } from '../contexts/AuthContext';
import { requestJson } from '../util/apiClient';
import { getAccessToken } from '../store/authStore';
import { hasAvatar, type AvatarChoice } from '../lib/avatarCharacters';

const path = '/api/account/avatar';
export type AccountAvatar = AvatarChoice & { user_uuid: string; avatar_revision: number };

export function readAvatar(value: unknown, owner: string): AccountAvatar {
  const avatar = value as AccountAvatar;
  if (!avatar || avatar.user_uuid !== owner || !Number.isSafeInteger(avatar.avatar_revision) || avatar.avatar_revision < 1 ||
      !(hasAvatar(value as Partial<AvatarChoice>) || (avatar.avatar_character === 0 && avatar.avatar_color === ''))) {
    throw Error('Invalid account avatar');
  }
  return avatar;
}

export function useAccountAvatar() {
  const owner = useAuth().user?.uuid;
  const state = useSWR(owner ? [path, owner] as const : null, async ([url, user]) => {
    const { data } = await requestJson<{data: unknown}>(url);
    return readAvatar(data, user);
  }, { keepPreviousData: false });
  return { ...state, current: state.data?.user_uuid === owner && !state.error ? state.data : undefined };
}

export async function saveAvatar(current: AccountAvatar, choice: AvatarChoice) {
  const token = getAccessToken();
  if (!token) throw Error('Signed out');
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), 15000);
  try {
    const { data } = await requestJson<{data: unknown}>(path, {
      method: 'PUT', retryAuthentication: false, signal: abort.signal,
      body: JSON.stringify({ expected_user_uuid: current.user_uuid, avatar_revision: current.avatar_revision, ...choice }),
    });
    const saved = readAvatar(data, current.user_uuid);
    if (abort.signal.aborted || token !== getAccessToken() || saved.avatar_revision !== current.avatar_revision + 1 ||
        saved.avatar_character !== choice.avatar_character || saved.avatar_color !== choice.avatar_color) {
      throw Error('Unconfirmed avatar');
    }
    return saved;
  } finally {
    clearTimeout(timer);
  }
}
