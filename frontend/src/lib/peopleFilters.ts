import { activeFiltersLabel } from './activeFilters'

/** The People page's filters, as its panel keeps them; "all" and empty mean not filtered. */
export type PeopleFilters = { accountType: string; signedIn: string; role: string; badge: string; serverId: string; discord: string }

type FilterChoice = { value: string; label: string; about?: string }

/** How people sign in: every MUM account, with a username of its own, or only through a media server. */
export const accountTypeChoices: readonly FilterChoice[] = [
  { value: 'all', label: 'All people' },
  { value: 'username', label: 'Has a MUM username', about: 'Can sign in with a username and password' },
  { value: 'server', label: 'Server sign-in only', about: 'Signs in through Plex, Jellyfin and so on' },
]
export const signedInChoices: readonly FilterChoice[] = [
  { value: 'all', label: 'Anyone' },
  { value: 'true', label: 'Has signed in' },
  { value: 'false', label: 'Never' },
]
export const discordChoices: readonly FilterChoice[] = [
  { value: 'all', label: 'Anyone' },
  { value: 'linked', label: 'Linked' },
  { value: 'not_linked', label: 'Not linked' },
]

/** How many filters are on. Sort, page size and search are not filters. */
export const countPeopleFilters = (f: PeopleFilters) =>
  [f.accountType !== 'all', f.signedIn !== 'all', f.role !== '', f.badge !== '', f.serverId !== 'all', f.discord !== 'all'].filter(Boolean).length

/** The Filters button's text. */
export const peopleFiltersLabel = (count: number) => (count === 0 ? 'Filters' : activeFiltersLabel(count))
