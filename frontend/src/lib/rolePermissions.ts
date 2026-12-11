/** The permissions a role can hold, as the server stores them (ID and name). */
export const ROLE_PERMISSIONS = [
  { id: 'admin', name: 'administrator' },
  { id: 'report_issues', name: 'report_issues' },
  { id: 'request_4k_movies', name: 'request_4k_movies' },
  { id: 'request_4k_series', name: 'request_4k_series' },
  { id: 'request_for_others', name: 'request_for_others' },
  { id: 'request_movies', name: 'request_movies' },
  { id: 'request_series', name: 'request_series' },
  { id: 'view_issues', name: 'view_issues' },
] as const

/** Whether MUM supports a stored permission: both its ID and name must match. */
export const permissionImplemented = (id: string, name: string) =>
  ROLE_PERMISSIONS.some((p) => p.id === id && p.name === name)

/** The Request category on the role editor, in the order it lists them. */
export const REQUEST_PERMISSIONS = [
  { id: 'request_movies', label: 'Request Movies', description: 'Can request movies.' },
  { id: 'request_series', label: 'Request Series', description: 'Can request series.' },
  { id: 'request_4k_movies', label: 'Request Movies in 4K', description: 'Can request movies from the 4K Radarr server.' },
  { id: 'request_4k_series', label: 'Request Series in 4K', description: 'Can request series from the 4K Sonarr server.' },
  { id: 'request_for_others', label: 'Request for Others', description: 'Can request titles for anyone who could request them.' },
] as const

/** The Issues category on the role editor. */
export const ISSUE_PERMISSIONS = [
  { id: 'report_issues', label: 'Report Issues', description: 'Can report issues and reply to their own.' },
  { id: 'view_issues', label: 'View Issues', description: 'Can read other people’s public issues.' },
] as const

/** The permissions below Administrator, by category, in the order the role editor lists them. */
export const MEMBER_PERMISSION_GROUPS = [
  { key: 'request', title: 'Request', hint: 'What members can ask to have added', permissions: REQUEST_PERMISSIONS },
  { key: 'issues', title: 'Issues', hint: 'What members can do with issues', permissions: ISSUE_PERMISSIONS },
] as const

/** Permissions only a role can hold; @everyone never offers them. */
export const ROLE_ONLY_PERMISSIONS: readonly string[] = ['request_for_others']

export const MEMBER_PERMISSION_IDS: readonly string[] = MEMBER_PERMISSION_GROUPS.flatMap((g) => g.permissions.map((p) => p.id))
