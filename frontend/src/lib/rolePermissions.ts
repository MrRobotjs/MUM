/** The permissions a role can hold, as the server stores them (ID and name). */
export const ROLE_PERMISSIONS = [
  { id: 'admin', name: 'administrator' },
  { id: 'advanced_requests', name: 'advanced_requests' },
  { id: 'auto_approve_4k_movies', name: 'auto_approve_4k_movies' },
  { id: 'auto_approve_4k_series', name: 'auto_approve_4k_series' },
  { id: 'auto_approve_movies', name: 'auto_approve_movies' },
  { id: 'auto_approve_music', name: 'auto_approve_music' },
  { id: 'auto_approve_series', name: 'auto_approve_series' },
  { id: 'delete_requests', name: 'delete_requests' },
  { id: 'manage_issues', name: 'manage_issues' },
  { id: 'manage_requests', name: 'manage_requests' },
  { id: 'remove_requested_media', name: 'remove_requested_media' },
  { id: 'report_issues', name: 'report_issues' },
  { id: 'request_4k_movies', name: 'request_4k_movies' },
  { id: 'request_4k_series', name: 'request_4k_series' },
  { id: 'request_for_others', name: 'request_for_others' },
  { id: 'request_movies', name: 'request_movies' },
  { id: 'request_music', name: 'request_music' },
  { id: 'request_series', name: 'request_series' },
  { id: 'review_requests', name: 'review_requests' },
  { id: 'view_issues', name: 'view_issues' },
  { id: 'view_requests', name: 'view_requests' },
] as const

/** Whether MUM supports a stored permission: both its ID and name must match. */
export const permissionImplemented = (id: string, name: string) =>
  ROLE_PERMISSIONS.some((p) => p.id === id && p.name === name)

/**
 * The Request category on the role editor, in the order it lists them. Children
 * appear under their parent, with removal nested under Delete Requests.
 */
export const REQUEST_PERMISSIONS = [
  { id: 'manage_requests', label: 'Manage Requests', description: 'Can review and delete requests, remove requested media where allowed and choose advanced options. Their own requests are approved automatically.' },
  { id: 'view_requests', label: 'View Requests', description: 'Can see every request, without deciding them.', parent: 'manage_requests' },
  { id: 'review_requests', label: 'Review Requests', description: 'Can see, approve, decline and retry requests, choose approval options and receive request notifications.', parent: 'manage_requests' },
  { id: 'delete_requests', label: 'Delete Requests', description: 'Can see and delete requests. Removing media requires a separate permission.', parent: 'manage_requests' },
  { id: 'remove_requested_media', label: 'Remove Requested Media', description: 'Can also remove or stop monitoring the media in its Arr app when deleting a request. Files are kept.', parent: 'delete_requests' },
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
  manage_requests: ['view_requests', 'review_requests', 'delete_requests', 'remove_requested_media', 'advanced_requests', 'auto_approve_movies', 'auto_approve_series', 'auto_approve_music', 'auto_approve_4k_movies', 'auto_approve_4k_series'],
  review_requests: ['view_requests'],
  delete_requests: ['view_requests'],
  manage_issues: ['view_issues', 'report_issues'],
} as const satisfies Record<string, readonly string[]>

const MANAGING_LABELS: Record<keyof typeof PERMISSION_INCLUDES, string> = { manage_requests: 'Manage Requests', review_requests: 'Review Requests', delete_requests: 'Delete Requests', manage_issues: 'Manage Issues' }

/** Permissions below Administrator that count only for an account with a MUM password. */
export const PASSWORD_PERMISSION_IDS: readonly string[] = ['delete_requests', 'manage_issues', 'manage_requests', 'remove_requested_media', 'review_requests']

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
  return parent ? MANAGING_LABELS[parent] : undefined
}

/**
 * A permission group's "all" checkbox: the permissions it switches (never a
 * managing permission, or what Manage Requests includes, which are given one
 * by one) and whether all of them are on.
 */
export function groupToggle(groupIds: readonly string[], held: readonly string[]) {
  const ids = groupIds.filter((id) => !(id in PERMISSION_INCLUDES) && !(PERMISSION_INCLUDES.manage_requests as readonly string[]).includes(id))
  return { ids, all: ids.every((id) => held.includes(id)) }
}

/**
 * The Issues category on the role editor. What Manage Issues includes has it
 * as parent and is shown indented under it.
 */
export const ISSUE_PERMISSIONS = [
  { id: 'manage_issues', label: 'Manage Issues', description: 'Can see, answer, change and delete every issue, and see who reported anonymous ones.' },
  { id: 'report_issues', label: 'Report Issues', description: 'Can report issues and reply to their own.', parent: 'manage_issues' },
  { id: 'view_issues', label: 'View Issues', description: 'Can read other people’s public issues.', parent: 'manage_issues' },
] as const

/** The permissions below Administrator, by category, in the order the role editor lists them. */
export const MEMBER_PERMISSION_GROUPS = [
  { key: 'request', title: 'Request', hint: 'What members can ask to have added', permissions: REQUEST_PERMISSIONS },
  { key: 'issues', title: 'Issues', hint: 'What members can do with issues', permissions: ISSUE_PERMISSIONS },
] as const

export const MEMBER_PERMISSION_IDS: readonly string[] = MEMBER_PERMISSION_GROUPS.flatMap((g) => g.permissions.map((p) => p.id))
