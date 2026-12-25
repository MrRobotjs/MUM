import { activeFiltersLabel } from './activeFilters'

/** The Users page's filters, as its panel keeps them; "all"/"none"/empty means not filtered. */
export type UserFilters = { userType: string; role: string; badge: string; serverId: string; filterType: string }

/** How many filters are on. Sort, page size and search are not filters. */
export const countUserFilters = (f: UserFilters) =>
  [f.userType !== 'all', f.role !== '', f.badge !== '', f.serverId !== 'all', f.filterType !== 'none'].filter(Boolean).length

/** The Filters button's text. */
export const userFiltersLabel = (count: number) => (count === 0 ? 'Filters' : activeFiltersLabel(count))
