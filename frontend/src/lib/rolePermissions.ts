/** The permissions a role can hold, as the server stores them (ID and name). */
export const ROLE_PERMISSIONS = [
  { id: 'admin', name: 'administrator' },
  { id: 'advanced_requests', name: 'advanced_requests' },
  { id: 'assign_roles', name: 'assign_roles' },
  { id: 'auto_approve_4k_movies', name: 'auto_approve_4k_movies' },
  { id: 'auto_approve_4k_series', name: 'auto_approve_4k_series' },
  { id: 'auto_approve_movies', name: 'auto_approve_movies' },
  { id: 'auto_approve_music', name: 'auto_approve_music' },
  { id: 'auto_approve_series', name: 'auto_approve_series' },
  { id: 'auto_languages', name: 'auto_languages' },
  { id: 'block_titles', name: 'block_titles' },
  { id: 'create_invites', name: 'create_invites' },
  { id: 'create_roles', name: 'create_roles' },
  { id: 'create_users', name: 'create_users' },
  { id: 'delete_history', name: 'delete_history' },
  { id: 'delete_issues', name: 'delete_issues' },
  { id: 'delete_requests', name: 'delete_requests' },
  { id: 'delete_roles', name: 'delete_roles' },
  { id: 'delete_users', name: 'delete_users' },
  { id: 'discord_bot', name: 'discord_bot' },
  { id: 'discover_settings', name: 'discover_settings' },
  { id: 'edit_arr_apps', name: 'edit_arr_apps' },
  { id: 'edit_everyone', name: 'edit_everyone' },
  { id: 'edit_invites', name: 'edit_invites' },
  { id: 'edit_media_servers', name: 'edit_media_servers' },
  { id: 'edit_plans', name: 'edit_plans' },
  { id: 'edit_roles', name: 'edit_roles' },
  { id: 'edit_users', name: 'edit_users' },
  { id: 'general_settings', name: 'general_settings' },
  { id: 'import_history', name: 'import_history' },
  { id: 'integrations_destinations', name: 'integrations_destinations' },
  { id: 'keep_searching', name: 'keep_searching' },
  { id: 'link_accounts', name: 'link_accounts' },
  { id: 'make_backups', name: 'make_backups' },
  { id: 'manage_arr_apps', name: 'manage_arr_apps' },
  { id: 'manage_history', name: 'manage_history' },
  { id: 'manage_invites', name: 'manage_invites' },
  { id: 'manage_issues', name: 'manage_issues' },
  { id: 'manage_libraries', name: 'manage_libraries' },
  { id: 'manage_media_servers', name: 'manage_media_servers' },
  { id: 'manage_members', name: 'manage_members' },
  { id: 'manage_requests', name: 'manage_requests' },
  { id: 'manage_roles', name: 'manage_roles' },
  { id: 'manage_settings', name: 'manage_settings' },
  { id: 'manage_streams', name: 'manage_streams' },
  { id: 'manage_subscriptions', name: 'manage_subscriptions' },
  { id: 'manage_users', name: 'manage_users' },
  { id: 'payment_settings', name: 'payment_settings' },
  { id: 'remove_arr_apps', name: 'remove_arr_apps' },
  { id: 'remove_media_servers', name: 'remove_media_servers' },
  { id: 'remove_requested_media', name: 'remove_requested_media' },
  { id: 'report_issues', name: 'report_issues' },
  { id: 'request_4k_movies', name: 'request_4k_movies' },
  { id: 'request_4k_series', name: 'request_4k_series' },
  { id: 'request_for_others', name: 'request_for_others' },
  { id: 'request_movies', name: 'request_movies' },
  { id: 'request_music', name: 'request_music' },
  { id: 'request_series', name: 'request_series' },
  { id: 'reveal_anonymous_reporters', name: 'reveal_anonymous_reporters' },
  { id: 'review_issues', name: 'review_issues' },
  { id: 'review_requests', name: 'review_requests' },
  { id: 'revoke_invites', name: 'revoke_invites' },
  { id: 'see_ip_addresses', name: 'see_ip_addresses' },
  { id: 'settle_sign_ups', name: 'settle_sign_ups' },
  { id: 'sign_in_settings', name: 'sign_in_settings' },
  { id: 'stop_streams', name: 'stop_streams' },
  { id: 'stuck_downloads', name: 'stuck_downloads' },
  { id: 'sync_libraries', name: 'sync_libraries' },
  { id: 'system_settings', name: 'system_settings' },
  { id: 'view_arr_apps', name: 'view_arr_apps' },
  { id: 'view_history', name: 'view_history' },
  { id: 'view_invites', name: 'view_invites' },
  { id: 'view_issues', name: 'view_issues' },
  { id: 'view_libraries', name: 'view_libraries' },
  { id: 'view_logs', name: 'view_logs' },
  { id: 'view_media_servers', name: 'view_media_servers' },
  { id: 'view_requests', name: 'view_requests' },
  { id: 'view_roles', name: 'view_roles' },
  { id: 'view_streams', name: 'view_streams' },
  { id: 'view_subscriptions', name: 'view_subscriptions' },
  { id: 'view_users', name: 'view_users' },
] as const

/** Whether MUM supports a stored permission: both its ID and name must match. */
export const permissionImplemented = (id: string, name: string) =>
  ROLE_PERMISSIONS.some((p) => p.id === id && p.name === name)

// A managing permission is the sum of the ones indented under it, nothing more.
const MANAGES = 'Everything indented below.'

/**
 * The Request category on the role editor, in the order it lists them. Children
 * appear under their parent, with removal nested under Delete Requests.
 */
export const REQUEST_PERMISSIONS = [
  { id: 'manage_requests', label: 'Manage Requests', description: MANAGES },
  { id: 'view_requests', label: 'View Requests', description: 'Can see every request, without deciding them.', parent: 'manage_requests' },
  { id: 'review_requests', label: 'Review Requests', description: 'Can see, approve, decline and retry requests, choose approval options and receive request notifications.', parent: 'manage_requests' },
  { id: 'delete_requests', label: 'Delete Requests', description: 'Can see and delete requests. Removing media requires a separate permission.', parent: 'manage_requests' },
  { id: 'remove_requested_media', label: 'Remove Requested Media', description: 'Can also remove or stop monitoring the media in its Arr app when deleting a request. Files are kept.', parent: 'delete_requests' },
  { id: 'block_titles', label: 'Block Titles', description: 'Can block titles nobody should request, and unblock them.', parent: 'manage_requests' },
  { id: 'advanced_requests', label: 'Advanced Requests', description: 'Can choose the app, quality profile, root folder and tags for a request.', parent: 'manage_requests' },
  { id: 'auto_approve_movies', label: 'Auto-Approve Movies', description: 'Movie requests are approved without review.', parent: 'manage_requests' },
  { id: 'auto_approve_series', label: 'Auto-Approve Series', description: 'Series requests are approved without review.', parent: 'manage_requests' },
  { id: 'auto_approve_music', label: 'Auto-Approve Music', description: 'Album requests are approved without review.', parent: 'manage_requests' },
  { id: 'auto_approve_4k_movies', label: 'Auto-Approve 4K Movies', description: '4K movie requests are approved without review.', parent: 'manage_requests' },
  { id: 'auto_approve_4k_series', label: 'Auto-Approve 4K Series', description: '4K series requests are approved without review.', parent: 'manage_requests' },
  { id: 'request_movies', label: 'Request Movies', description: 'Can request movies.' },
  { id: 'request_series', label: 'Request Series', description: 'Can request series.' },
  { id: 'request_music', label: 'Request Music', description: 'Can request albums.' },
  { id: 'request_4k_movies', label: 'Request Movies in 4K', description: 'Can request movies from the 4K Radarr app.' },
  { id: 'request_4k_series', label: 'Request Series in 4K', description: 'Can request series from the 4K Sonarr app.' },
  { id: 'request_for_others', label: 'Request for Others', description: 'Can request titles for anyone who could request them.' },
] as const

/** What each managing permission gives its holders too, as the server has it. */
export const PERMISSION_INCLUDES = {
  manage_requests: ['view_requests', 'review_requests', 'delete_requests', 'remove_requested_media', 'block_titles', 'advanced_requests', 'auto_approve_movies', 'auto_approve_series', 'auto_approve_music', 'auto_approve_4k_movies', 'auto_approve_4k_series'],
  review_requests: ['view_requests'],
  delete_requests: ['view_requests'],
  manage_issues: ['view_issues', 'report_issues', 'review_issues', 'delete_issues', 'reveal_anonymous_reporters'],
  delete_issues: ['view_issues'],
  reveal_anonymous_reporters: ['view_issues'],
  review_issues: ['view_issues'],
  manage_users: ['view_users', 'create_users', 'edit_users', 'link_accounts', 'delete_users'],
  create_users: ['view_users'],
  edit_users: ['view_users'],
  link_accounts: ['view_users'],
  delete_users: ['view_users'],
  manage_roles: ['view_roles', 'create_roles', 'edit_roles', 'delete_roles', 'assign_roles', 'edit_everyone'],
  create_roles: ['view_roles'],
  edit_roles: ['view_roles'],
  delete_roles: ['view_roles'],
  assign_roles: ['view_roles'],
  edit_everyone: ['view_roles'],
  manage_invites: ['view_invites', 'create_invites', 'edit_invites', 'revoke_invites', 'settle_sign_ups'],
  create_invites: ['view_invites'],
  edit_invites: ['view_invites'],
  revoke_invites: ['view_invites'],
  settle_sign_ups: ['view_invites'],
  manage_subscriptions: ['view_subscriptions', 'edit_plans', 'manage_members', 'payment_settings'],
  edit_plans: ['view_subscriptions'],
  manage_members: ['view_subscriptions'],
  payment_settings: ['view_subscriptions'],
  manage_streams: ['view_streams', 'stop_streams'],
  stop_streams: ['view_streams'],
  manage_history: ['view_history', 'delete_history', 'import_history'],
  delete_history: ['view_history'],
  import_history: ['view_history'],
  manage_libraries: ['view_libraries', 'sync_libraries'],
  sync_libraries: ['view_libraries'],
  manage_media_servers: ['view_media_servers', 'edit_media_servers', 'remove_media_servers', 'auto_languages'],
  edit_media_servers: ['view_media_servers'],
  remove_media_servers: ['view_media_servers'],
  auto_languages: ['view_media_servers'],
  manage_arr_apps: ['view_arr_apps', 'edit_arr_apps', 'remove_arr_apps', 'keep_searching', 'stuck_downloads'],
  edit_arr_apps: ['view_arr_apps'],
  remove_arr_apps: ['view_arr_apps'],
  keep_searching: ['view_arr_apps'],
  stuck_downloads: ['view_arr_apps'],
  manage_settings: ['general_settings', 'sign_in_settings', 'discover_settings', 'integrations_destinations', 'discord_bot', 'system_settings', 'make_backups', 'view_logs'],
} as const satisfies Record<string, readonly string[]>

/** Permissions below Administrator that manage MUM. */
export const MANAGING_PERMISSION_IDS: readonly string[] = ['assign_roles', 'auto_languages', 'block_titles', 'create_invites', 'create_roles', 'create_users', 'delete_history', 'delete_issues', 'delete_requests', 'delete_roles', 'delete_users', 'discord_bot', 'discover_settings', 'edit_arr_apps', 'edit_everyone', 'edit_invites', 'edit_media_servers', 'edit_plans', 'edit_roles', 'edit_users', 'general_settings', 'import_history', 'integrations_destinations', 'keep_searching', 'link_accounts', 'make_backups', 'manage_arr_apps', 'manage_history', 'manage_invites', 'manage_issues', 'manage_libraries', 'manage_media_servers', 'manage_members', 'manage_requests', 'manage_roles', 'manage_settings', 'manage_streams', 'manage_subscriptions', 'manage_users', 'payment_settings', 'remove_arr_apps', 'remove_media_servers', 'remove_requested_media', 'reveal_anonymous_reporters', 'review_issues', 'review_requests', 'revoke_invites', 'see_ip_addresses', 'settle_sign_ups', 'sign_in_settings', 'stop_streams', 'stuck_downloads', 'sync_libraries', 'system_settings', 'view_arr_apps', 'view_history', 'view_invites', 'view_libraries', 'view_logs', 'view_media_servers', 'view_roles', 'view_streams', 'view_subscriptions', 'view_users']

/**
 * What Remove Requested Media still waits for, or undefined when it works.
 * It can be turned on before then. appAllows is undefined until known.
 */
export function removalStatus(held: readonly string[], appAllows: boolean | undefined): string | undefined {
  const canDelete = held.includes('delete_requests') || held.includes('manage_requests')
  if (!canDelete) return appAllows === false
    ? 'Works once members have Delete Requests and an Arr app allows it.'
    : 'Works once members have Delete Requests, from this role or another.'
  return appAllows === false ? 'Works once an Arr app allows it.' : undefined
}

/** Store each explicit grant independently. Included permissions come from the parent. */
export function changeRolePermission(held: readonly string[], id: string, on: boolean) {
  return MEMBER_PERMISSION_IDS.filter((p) => p === id ? on : held.includes(p))
}

/** The managing permission, by label, through which held already gives id. */
export function includedBy(held: readonly string[], id: string): string | undefined {
  const parent = (Object.keys(PERMISSION_INCLUDES) as (keyof typeof PERMISSION_INCLUDES)[])
    .find((p) => held.includes(p) && (PERMISSION_INCLUDES[p] as readonly string[]).includes(id))
  return parent && permissionLabel(parent)
}

/**
 * The Issues category on the role editor. What Manage Issues includes has it
 * as parent and is shown indented under it.
 */
export const ISSUE_PERMISSIONS = [
  { id: 'manage_issues', label: 'Manage Issues', description: MANAGES },
  { id: 'report_issues', label: 'Report Issues', description: 'Can report issues and reply to their own.', parent: 'manage_issues' },
  { id: 'view_issues', label: 'View Issues', description: 'Can read other people’s public issues.', parent: 'manage_issues' },
  { id: 'review_issues', label: 'Review Issues', description: 'Can read private issues, edit issues and replies, change status and progress, lock conversations and receive issue notifications.', parent: 'manage_issues' },
  { id: 'delete_issues', label: 'Delete Issues', description: 'Can delete issues they can read.', parent: 'manage_issues' },
  { id: 'reveal_anonymous_reporters', label: 'Reveal Anonymous Reporters', description: 'Can see hidden reporter and follower names on issues they can read.', parent: 'manage_issues' },
] as const

/** The Users category: they reach only people whose highest role is below one's own. */
export const USER_PERMISSIONS = [
  { id: 'manage_users', label: 'Manage Users', description: MANAGES },
  { id: 'view_users', label: 'View Users', description: 'Can see the user list, their accounts and the notes about them.', parent: 'manage_users' },
  { id: 'create_users', label: 'Create Users', description: 'Can add MUM accounts.', parent: 'manage_users' },
  { id: 'edit_users', label: 'Edit Users', description: 'Can change library access, expiration, request limits and notes, turn accounts on or off and sign people out.', parent: 'manage_users' },
  { id: 'link_accounts', label: 'Link Accounts', description: 'Can link media server accounts to people, move them and unlink them.', parent: 'manage_users' },
  { id: 'delete_users', label: 'Delete Users', description: 'Can delete people and their server accounts, and clear out inactive users.', parent: 'manage_users' },
] as const

/** The Roles category. Nobody gives a permission they don't have themselves. */
export const ROLES_PERMISSIONS = [
  { id: 'manage_roles', label: 'Manage Roles', description: MANAGES },
  { id: 'view_roles', label: 'View Roles', description: 'Can see roles, what they allow and who has them.', parent: 'manage_roles' },
  { id: 'create_roles', label: 'Create Roles', description: 'Can create roles below their own.', parent: 'manage_roles' },
  { id: 'edit_roles', label: 'Edit Roles', description: 'Can change the name, look, order and permissions of roles below their own. They can only give permissions they have themselves.', parent: 'manage_roles' },
  { id: 'delete_roles', label: 'Delete Roles', description: 'Can delete roles below their own.', parent: 'manage_roles' },
  { id: 'assign_roles', label: 'Assign Roles', description: 'Can give and take away roles below their own.', parent: 'manage_roles' },
  { id: 'edit_everyone', label: 'Edit @everyone', description: 'Can change what every account can do. They can only give permissions they have themselves.', parent: 'manage_roles' },
] as const

/** The Invites category. */
export const INVITE_PERMISSIONS = [
  { id: 'manage_invites', label: 'Manage Invites', description: MANAGES },
  { id: 'view_invites', label: 'View Invites', description: 'Can see invites and who used them.', parent: 'manage_invites' },
  { id: 'create_invites', label: 'Create Invites', description: 'Can make new invites and copy their links.', parent: 'manage_invites' },
  { id: 'edit_invites', label: 'Edit Invites', description: 'Can change existing invites.', parent: 'manage_invites' },
  { id: 'revoke_invites', label: 'Revoke Invites', description: 'Can stop invites from working, and archive and delete them.', parent: 'manage_invites' },
  { id: 'settle_sign_ups', label: 'Settle Sign-ups', description: 'Can finish or cancel sign-ups that got stuck.', parent: 'manage_invites' },
] as const

/** The Subscriptions category. */
export const SUBSCRIPTION_PERMISSIONS = [
  { id: 'manage_subscriptions', label: 'Manage Subscriptions', description: MANAGES },
  { id: 'view_subscriptions', label: 'View Subscriptions', description: 'Can see plans, members and who still has to pay.', parent: 'manage_subscriptions' },
  { id: 'edit_plans', label: 'Edit Plans', description: 'Can create, change and archive plans.', parent: 'manage_subscriptions' },
  { id: 'manage_members', label: 'Manage Members', description: 'Can put people ranked below them on a plan, mark them as paid, move or end them.', parent: 'manage_subscriptions' },
  { id: 'payment_settings', label: 'Payment Settings', description: 'Can change how payments work and connect Stripe.', parent: 'manage_subscriptions' },
] as const

/** The Streams category. */
export const STREAM_PERMISSIONS = [
  { id: 'manage_streams', label: 'Manage Streams', description: MANAGES },
  { id: 'view_streams', label: 'View Streams', description: 'Can see what everyone is watching now.', parent: 'manage_streams' },
  { id: 'stop_streams', label: 'Stop Streams', description: 'Can stop the streams of people ranked below them, with a message.', parent: 'manage_streams' },
] as const

/** The History category. */
export const HISTORY_PERMISSIONS = [
  { id: 'manage_history', label: 'Manage History', description: MANAGES },
  { id: 'view_history', label: 'View History', description: 'Can see everyone’s history and the graphs.', parent: 'manage_history' },
  { id: 'delete_history', label: 'Delete History', description: 'Can delete recorded plays.', parent: 'manage_history' },
  { id: 'import_history', label: 'Import History', description: 'Can import older plays from a server or Tautulli.', parent: 'manage_history' },
] as const

/** The Privacy category. */
export const PRIVACY_PERMISSIONS = [
  { id: 'see_ip_addresses', label: 'See IP Addresses', description: 'Can see addresses and places in streams, history and on the map. Without it they are hidden.' },
] as const

/** The Libraries category. */
export const LIBRARY_PERMISSIONS = [
  { id: 'manage_libraries', label: 'Manage Libraries', description: MANAGES },
  { id: 'view_libraries', label: 'View Libraries', description: 'Can browse every library and its statistics.', parent: 'manage_libraries' },
  { id: 'sync_libraries', label: 'Sync Libraries', description: 'Can sync and refresh libraries, and clear saved items.', parent: 'manage_libraries' },
] as const

/** The Media Servers category. */
export const MEDIA_SERVER_PERMISSIONS = [
  { id: 'manage_media_servers', label: 'Manage Media Servers', description: MANAGES },
  { id: 'view_media_servers', label: 'View Media Servers', description: 'Can see servers, their status and accounts.', parent: 'manage_media_servers' },
  { id: 'edit_media_servers', label: 'Edit Media Servers', description: 'Can add servers, change their connection and schedule, and sync their users.', parent: 'manage_media_servers' },
  { id: 'remove_media_servers', label: 'Remove Media Servers', description: 'Can remove servers from MUM.', parent: 'manage_media_servers' },
  { id: 'auto_languages', label: 'Auto Languages', description: 'Can choose and run the audio and subtitle language rules.', parent: 'manage_media_servers' },
] as const

/** The Arr Apps category. */
export const ARR_APP_PERMISSIONS = [
  { id: 'manage_arr_apps', label: 'Manage Arr Apps', description: MANAGES },
  { id: 'view_arr_apps', label: 'View Arr Apps', description: 'Can see the overview, health and what was searched for.', parent: 'manage_arr_apps' },
  { id: 'edit_arr_apps', label: 'Edit Arr Apps', description: 'Can add apps, change them and choose which take requests.', parent: 'manage_arr_apps' },
  { id: 'remove_arr_apps', label: 'Remove Arr Apps', description: 'Can remove apps from MUM.', parent: 'manage_arr_apps' },
  { id: 'keep_searching', label: 'Keep Searching', description: 'Can change its settings and search now.', parent: 'manage_arr_apps' },
  { id: 'stuck_downloads', label: 'Stuck Downloads', description: 'Can change its settings and check now.', parent: 'manage_arr_apps' },
] as const

/** The Settings category. */
export const SETTINGS_PERMISSIONS = [
  { id: 'manage_settings', label: 'Manage Settings', description: MANAGES },
  { id: 'general_settings', label: 'General Settings', description: 'Can change the app name, the Home page message and profiles, and see the badges.', parent: 'manage_settings' },
  { id: 'sign_in_settings', label: 'Sign-in Settings', description: 'Can choose who can sign in, and how.', parent: 'manage_settings' },
  { id: 'discover_settings', label: 'Discover Settings', description: 'Can set up Discover, TMDB and the default request limits.', parent: 'manage_settings' },
  { id: 'integrations_destinations', label: 'Integrations and Destinations', description: 'Can set up Discord sign-in, the map key and where MUM sends messages.', parent: 'manage_settings' },
  { id: 'discord_bot', label: 'Discord Bot', description: 'Can set up the Discord bot and choose what it shows in Discord, also who is watching and who asked for what.', parent: 'manage_settings' },
  { id: 'system_settings', label: 'System Settings', description: 'Can change the network, sessions, when jobs run, the cache and what API Debug records.', parent: 'manage_settings' },
  { id: 'make_backups', label: 'Make Backups', description: 'Can see the list of backups and make one now. Only the owner can download, restore or delete them.', parent: 'manage_settings' },
  { id: 'view_logs', label: 'View Logs', description: 'Can see recent activity and API Debug. Reading what API Debug recorded also needs See IP Addresses.', parent: 'manage_settings' },
] as const

/** One permission as the role editor lists it. */
export type EditorPermission = { id: string; label: string; description: string; parent?: string }

/** One category of the role editor. */
export type PermissionGroup = { key: 'request' | 'issues' | 'users' | 'roles' | 'invites' | 'subscriptions' | 'streams' | 'history' | 'privacy' | 'libraries' | 'mediaServers' | 'arrApps' | 'settings'; title: string; hint: string; permissions: readonly EditorPermission[] }

/** The permissions below Administrator, by category, in the order the role editor lists them. */
export const MEMBER_PERMISSION_GROUPS: readonly PermissionGroup[] = [
  { key: 'request', title: 'Request', hint: 'What members can ask to have added', permissions: REQUEST_PERMISSIONS },
  { key: 'issues', title: 'Issues', hint: 'What members can do with issues', permissions: ISSUE_PERMISSIONS },
  { key: 'users', title: 'Users', hint: 'The people who use MUM', permissions: USER_PERMISSIONS },
  { key: 'roles', title: 'Roles', hint: 'What other people can do', permissions: ROLES_PERMISSIONS },
  { key: 'invites', title: 'Invites', hint: 'Links that let people join', permissions: INVITE_PERMISSIONS },
  { key: 'subscriptions', title: 'Subscriptions', hint: 'Plans, members and payments', permissions: SUBSCRIPTION_PERMISSIONS },
  { key: 'streams', title: 'Streams', hint: 'What people watch right now', permissions: STREAM_PERMISSIONS },
  { key: 'history', title: 'History', hint: 'What people watched', permissions: HISTORY_PERMISSIONS },
  { key: 'privacy', title: 'Privacy', hint: 'Details that say where someone is', permissions: PRIVACY_PERMISSIONS },
  { key: 'libraries', title: 'Libraries', hint: 'What is on your servers', permissions: LIBRARY_PERMISSIONS },
  { key: 'mediaServers', title: 'Media Servers', hint: 'Plex, Jellyfin and the others', permissions: MEDIA_SERVER_PERMISSIONS },
  { key: 'arrApps', title: 'Arr Apps', hint: 'The apps that find and download', permissions: ARR_APP_PERMISSIONS },
  { key: 'settings', title: 'Settings', hint: 'How MUM itself works', permissions: SETTINGS_PERMISSIONS },
]

const idsOf = (groups: readonly PermissionGroup[]) => groups.flatMap((g) => g.permissions.map((p) => p.id))
export const MEMBER_PERMISSION_IDS: readonly string[] = idsOf(MEMBER_PERMISSION_GROUPS)
/** The permissions @everyone can hold: every one a role can, by ID. */
export const EVERYONE_PERMISSION_IDS: readonly string[] = ['admin', ...MEMBER_PERMISSION_IDS]

export function permissionLabel(id: string): string {
  return MEMBER_PERMISSION_GROUPS.flatMap((g) => g.permissions).find((p) => p.id === id)?.label ?? id
}

/** How much of a category a role gives: "All on", or "3 of 6". */
export function groupCount(group: PermissionGroup, held: readonly string[], administrator: boolean): string {
  const on = group.permissions.filter((p) => administrator || held.includes(p.id) || includedBy(held, p.id)).length
  return on === group.permissions.length ? 'All on' : `${on} of ${group.permissions.length}`
}

/** The categories with only the permissions whose name, description or category has the words searched for. */
export function findPermissions(groups: readonly PermissionGroup[], search: string): PermissionGroup[] {
  const words = search.trim().toLowerCase()
  if (!words) return [...groups]
  return groups
    .map((g) => ({ ...g, permissions: g.permissions.filter((p) => `${p.label} ${p.description} ${g.title}`.toLowerCase().includes(words)) }))
    .filter((g) => g.permissions.length > 0)
}
