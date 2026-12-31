import { LOGIN_PATH, HOME_PATH } from './appLinks';
export { LOGIN_PATH, HOME_PATH, ACCOUNT_PATH } from './appLinks';

function canonicalPath(input: unknown): { pathname: string; path: string } | null {
  if (typeof input !== 'string' || input.length > 2048 || !input.startsWith('/') || input.startsWith('//')) return null;
  if (/[\\\u0000-\u0020\u007f]/.test(input)) return null;
  try {
    // Decode the pathname before URL normalization so encoded separators and dot
    // segments receive the same security classification as routed addresses.
    const split = input.search(/[?#]/);
    const rawPath = split < 0 ? input : input.slice(0, split);
    const suffix = split < 0 ? '' : input.slice(split);
    const decoded = decodeURIComponent(rawPath);
    // Reject nested encoding rather than allowing different consumers to decode
    // it a different number of times. Validate escapes in search/hash as well.
    if (/[\\\u0000-\u001f\u007f]/.test(decodeURIComponent(suffix))) return null;
    if (/[\\%\u0000-\u0020\u007f?#]/.test(decoded) || decoded.startsWith('//')) return null;
    const url = new URL(decoded, 'https://mum.invalid');
    if (url.origin !== 'https://mum.invalid') return null;
    const pathname = url.pathname.replace(/\/+$/, '') || '/';
    if (pathname.startsWith('//') || new URL(pathname + suffix, 'https://mum.invalid').origin !== 'https://mum.invalid') return null;
    return { pathname, path: pathname + suffix };
  } catch { return null; }
}

export const isAdminPath = (path: string): boolean => {
  const pathname = canonicalPath(path)?.pathname;
  return pathname === '/admin' || Boolean(pathname?.startsWith('/admin/'));
};
/**
 * Whether the page already open is an Admin page. Unlike isAdminPath, which
 * vets an address before it is followed, this accepts names with a space or a
 * % in them, such as a server account's.
 */
export const isAdminRoute = (pathname: string): boolean => /^\/admin(\/|$)/.test(pathname);
export const safeNextPath = (next: unknown): string | null => {
  const path = canonicalPath(next);
  return path && path.pathname !== LOGIN_PATH ? path.path : null;
};
// The settings of an Arr app open for whoever can change any of them.
const ARR_APP_SETTINGS = ['edit_arr_apps', 'remove_arr_apps', 'keep_searching', 'stuck_downloads'] as const;
// The Settings overview opens for whoever has something to set there. Roles and
// media servers can be seen without it.
const SETTINGS_OVERVIEW = [
  'general_settings', 'sign_in_settings', 'discover_settings', 'integrations_destinations', 'discord_bot', 'system_settings', 'make_backups', 'view_logs',
  ...ARR_APP_SETTINGS, 'edit_media_servers', 'remove_media_servers', 'auto_languages', 'import_history', 'payment_settings',
] as const;
/** The permissions an Admin page opens with, any one of them. Pages without their own are for administrators. */
export const adminPagePermissions = (pathname: string): readonly string[] => {
  const path = pathname.replace(/\/+$/, '');
  const within = (page: string) => path === page || path.startsWith(`${page}/`);
  if (path === '/admin/dashboard') return ['view_logs'];
  if (within('/admin/users') || path === '/admin/settings/people') return ['view_users'];
  if (path === '/admin/settings/roles/new') return ['create_roles'];
  if (within('/admin/settings/roles')) return ['view_roles'];
  if (path === '/admin/invites') return ['view_invites'];
  if (path === '/admin/subscriptions') return ['view_subscriptions'];
  if (within('/admin/subscriptions/plans')) return ['edit_plans'];
  if (path === '/admin/settings/subscriptions') return ['payment_settings'];
  if (path === '/admin/streaming') return ['view_streams'];
  if (path === '/admin/history' || path === '/admin/graphs') return ['view_history'];
  if (within('/admin/settings/media-servers')) return [/\/servers\//.test(path) ? 'edit_media_servers' : 'view_media_servers'];
  if (within('/admin/arr-apps')) return ['view_arr_apps'];
  if (within('/admin/settings/arr-apps')) return ARR_APP_SETTINGS;
  if (path === '/admin/settings') return SETTINGS_OVERVIEW;
  if (path === '/admin/settings/general' || path === '/admin/settings/badges') return ['general_settings'];
  if (path === '/admin/settings/users/general') return ['sign_in_settings', 'system_settings', 'general_settings'];
  if (path === '/admin/settings/discover') return ['discover_settings', 'edit_arr_apps'];
  if (path === '/admin/settings/integrations') return ['integrations_destinations', 'discord_bot', 'discover_settings'];
  if (path === '/admin/settings/integrations/discord/bot') return ['discord_bot'];
  if (within('/admin/settings/integrations') || path === '/admin/settings/destinations') return ['integrations_destinations'];
  if (['/admin/settings/info', '/admin/settings/network', '/admin/settings/cache'].includes(path)) return ['system_settings'];
  if (path === '/admin/settings/backups') return ['make_backups'];
  if (path === '/admin/settings/jobs') return ['edit_media_servers', 'auto_languages', 'system_settings'];
  if (path === '/admin/settings/api-debug') return ['view_logs', 'system_settings'];
  if (within('/admin/servers')) {
    // A server's pages: /admin/servers/<kind>/<name>/<page>/…
    const [page, below] = path.split('/').slice(5);
    if (page === 'libraries') return ['view_libraries'];
    if (page === 'history' || page === 'graphs') return ['view_history'];
    if (page === 'users' && below) return ['view_users'];
    return ['view_media_servers'];
  }
  return ['administrator'];
};
/** Whether an account can open a page, given as an address or a route template. */
export const canOpenPage = (path: string, hasPermission: (permission: string) => boolean): boolean =>
  !isAdminRoute(path) || adminPagePermissions(path).some(hasPermission);
export const postLoginPath = (next: unknown, permissions: readonly string[]): string => {
  const path = safeNextPath(next);
  if (!path) return HOME_PATH;
  return canOpenPage(canonicalPath(path)!.pathname, permission => permissions.includes(permission)) ? path : HOME_PATH;
};
export type GuardDecision = 'loading' | 'login' | 'home' | 'error' | 'allow';
export const guardDecision = (state: { loading: boolean; unauthorized: boolean; failed: boolean; signedIn: boolean; allowed: boolean }, require: 'signed-in' | 'admin'): GuardDecision => {
  if (state.loading) return 'loading';
  if (state.unauthorized) return 'login';
  if (state.failed) return 'error';
  if (!state.signedIn) return 'login';
  if (require === 'admin' && !state.allowed) return 'home';
  return 'allow';
};
