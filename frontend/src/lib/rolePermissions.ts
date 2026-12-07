/** The permissions a role can hold, as the server stores them (ID and name). */
export const ROLE_PERMISSIONS = [
  { id: 'admin', name: 'administrator' },
  { id: 'request_movies', name: 'request_movies' },
  { id: 'request_series', name: 'request_series' },
] as const

/** Whether MUM supports a stored permission: both its ID and name must match. */
export const permissionImplemented = (id: string, name: string) =>
  ROLE_PERMISSIONS.some((p) => p.id === id && p.name === name)

/** The Request category on the role editor, in the order it lists them. */
export const REQUEST_PERMISSIONS = [
  { id: 'request_movies', label: 'Request Movies', description: 'Can request movies.' },
  { id: 'request_series', label: 'Request Series', description: 'Can request series.' },
] as const

export const REQUEST_PERMISSION_IDS: readonly string[] = REQUEST_PERMISSIONS.map((p) => p.id)
