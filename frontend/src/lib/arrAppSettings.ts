import type { ArrAppSettingsTab } from '../router/appLinks'

const TAB_PERMISSIONS: readonly (readonly [ArrAppSettingsTab, string])[] = [
  ['connection', 'edit_arr_apps'],
  ['keep-searching', 'keep_searching'],
  ['stuck-downloads', 'stuck_downloads'],
]

/** The tabs of an Arr app's settings an account can change, in order. */
export const arrAppSettingsTabs = (hasPermission: (permission: string) => boolean): ArrAppSettingsTab[] =>
  TAB_PERMISSIONS.filter(([, permission]) => hasPermission(permission)).map(([tab]) => tab)
