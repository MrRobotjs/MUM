import { BACKUPS_PATH, fetchBackups, type Backups } from '../lib/backups';
import useSWR from 'swr';
import { DISCORD_ADD_MEMBERS_PATH, type DiscordAddMembers } from '../lib/discordSignIn';
import { requestJson } from '../util/apiClient';
import type { NetworkSettings } from '../lib/networkSettings';

export type GeneralSettings = {
  app_name: string;
};

export type DiscordSettings = {
  revision: number;
  enable_oauth: boolean;
  client_id: string | null;
  client_secret_set: boolean;
  oauth_auth_url: string | null;
  redirect_uri_invite: string | null;
  redirect_uri_admin: string | null;
  default_require_discord_auth: boolean;
  default_require_discord_guild_membership: boolean;
  enable_membership_requirement: boolean;
  guild_id: string | null;
  // The Discord server's name, read from its invite link.
  guild_name?: string | null;
  server_invite_url: string | null;
  // Why the redirect address will not work, if it will not.
  redirect_problem?: 'missing' | 'not_https' | null;
  sign_in_enabled?: boolean;
  sign_in_admins?: boolean;
  // Invites add people to the Discord server when they connect Discord.
  add_members?: boolean;
  // Someone who isn't an administrator changed the application: Discord isn't
  // used until an administrator allows it.
  sign_in_waiting?: boolean;
  // Whether invitations may require Discord sign-in and server membership.
  invite_ready?: boolean;
  membership_ready?: boolean;
  verified_at?: string | null;
  admin_linked: boolean;
  admin_user: {
    username: string | null;
    id: string | null;
    avatar: string | null;
  } | null;
};

type SettingsResponse<T> = {
  data: T;
  meta: {
    request_id: string;
  };
};

export const useGeneralSettings = () => {
  const { data, error, isLoading, mutate } = useSWR<SettingsResponse<GeneralSettings>>(
    '/api/settings/general',
    (url: string) => requestJson<SettingsResponse<GeneralSettings>>(url)
  );

  return {
    settings: data?.data ?? null,
    loading: isLoading,
    error,
    refresh: mutate,
  };
};

/** How MUM is reached. While a change waits for a restart it is read again regularly, so the message goes away once MUM has restarted. */
export const useNetworkSettings = () => {
  const { data, error, isLoading, mutate } = useSWR<{ data: NetworkSettings }>(
    '/api/settings/network',
    (url: string) => requestJson<{ data: NetworkSettings }>(url),
    { refreshInterval: (latest) => (latest?.data.restart_needed.length ? 5000 : 0) }
  );

  return { settings: data?.data ?? null, loading: isLoading, error, refresh: mutate };
};

/** The backups. Read again while one is made or a restore is checked, more often while a restore waits for a restart, and otherwise each minute. */
export const useBackups = () => {
  const { data, error, isLoading, mutate } = useSWR<{ data: Backups }>(BACKUPS_PATH, fetchBackups, {
    refreshInterval: (latest) => (latest?.data.making || latest?.data.restore?.state === 'checking' ? 1000 : latest?.data.restore?.state === 'ready' ? 5000 : 60000),
  });
  return { data: data?.data ?? null, loading: isLoading, error, refresh: mutate };
};

/** Whether MUM's bot can add people to the Discord server. MUM asks Discord each time, also when someone comes back to this page. */
export const useDiscordAddMembers = (enabled: boolean) => {
  const { data, error, isValidating, mutate } = useSWR<{ data: DiscordAddMembers }>(
    enabled ? DISCORD_ADD_MEMBERS_PATH : null,
    (url: string) => requestJson<{ data: DiscordAddMembers }>(url),
    { shouldRetryOnError: false }
  );
  return { status: data?.data ?? null, error, checking: isValidating, check: () => mutate() };
};

/** How Discord is set up. Off (enabled false) reads nothing. */
export const useDiscordSettings = (enabled = true) => {
  const { data, error, isLoading, mutate } = useSWR<SettingsResponse<DiscordSettings>>(
    enabled ? '/api/settings/discord' : null,
    (url: string) => requestJson<SettingsResponse<DiscordSettings>>(url)
  );

  return {
    settings: data?.data ?? null,
    loading: isLoading,
    error,
    refresh: mutate,
  };
};
