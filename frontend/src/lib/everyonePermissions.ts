import { requestJson } from '../util/apiClient'

/** What @everyone can do: the Request and Issues permissions every account holds before its roles add more. */
export type EveryonePermissions = { permission_ids: string[]; snapshot_revision: number }

const EVERYONE_PERMISSIONS = ['report_issues', 'request_4k_movies', 'request_4k_series', 'request_movies', 'request_series', 'view_issues']

export function parseEveryonePermissions(value: unknown): EveryonePermissions {
  const v = value as EveryonePermissions
  if (!v || !Array.isArray(v.permission_ids) || !v.permission_ids.every((id) => EVERYONE_PERMISSIONS.includes(id)) ||
    new Set(v.permission_ids).size !== v.permission_ids.length || !Number.isSafeInteger(v.snapshot_revision) || v.snapshot_revision < 1)
    throw Error('Invalid @everyone permissions')
  return { permission_ids: [...v.permission_ids].sort(), snapshot_revision: v.snapshot_revision }
}

export const EVERYONE_PERMISSIONS_PATH = '/api/admin-roles/everyone'

export async function fetchEveryonePermissions(path: string): Promise<EveryonePermissions> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseEveryonePermissions(data)
}

/** Whether the form differs from what's saved, in any order. */
export const everyoneChanged = (saved: readonly string[], form: readonly string[]) =>
  saved.length !== form.length || saved.some((id) => !form.includes(id))

export async function saveEveryonePermissions(actor: string, saved: EveryonePermissions, permissions: string[]): Promise<EveryonePermissions> {
  const { data } = await requestJson<{ data: unknown }>(EVERYONE_PERMISSIONS_PATH, { method: 'PUT', retryAuthentication: false,
    body: JSON.stringify({ expected_actor_uuid: actor, snapshot_revision: saved.snapshot_revision, permission_ids: permissions }) })
  return parseEveryonePermissions(data)
}
