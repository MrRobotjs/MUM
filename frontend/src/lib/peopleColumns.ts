// The People table's columns in order, after the person, and the permission
// some of them need.
export type PeopleColumn = 'servers' | 'roles' | 'signIn' | 'lastStreamed' | 'added' | 'totalPlays' | 'watchTime' | 'lastKnownIp'

const columns: readonly { id: PeopleColumn; label: string; needs?: string }[] = [
  { id: 'servers', label: 'Servers' },
  { id: 'roles', label: 'Roles' },
  { id: 'signIn', label: 'MUM sign-in' },
  { id: 'lastStreamed', label: 'Last streamed' },
  { id: 'added', label: 'Added' },
  { id: 'totalPlays', label: 'Total plays', needs: 'view_history' },
  { id: 'watchTime', label: 'Watch time', needs: 'view_history' },
  { id: 'lastKnownIp', label: 'Last known IP', needs: 'see_ip_addresses' },
]

/** The columns this account may see. */
export const peopleColumns = (hasPermission: (permission: string) => boolean) => columns.filter(column => !column.needs || hasPermission(column.needs))

/** Hidden until someone chooses them. */
export const extraPeopleColumns: readonly PeopleColumn[] = ['totalPlays', 'watchTime', 'lastKnownIp']

/** How someone signs in to MUM: with their MUM username, or the services they can sign in through. */
export const signInWith = (username: string | undefined, services: readonly string[]) =>
  username ? 'MUM username' : [...new Set(services)].join(', ') || 'No sign-in'

/** A play in one line: the show or album before the title. */
export const playName = (play: { title: string; parent_title: string | null }) =>
  [play.parent_title, play.title].filter(Boolean).join(' · ')
