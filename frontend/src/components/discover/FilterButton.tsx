import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFilter } from '@fortawesome/free-solid-svg-icons'
import { activeFiltersLabel } from '../../lib/activeFilters'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

/** Opens a Discover page's sort and filters, beside its search box; the number on it says how many filters are on. */
export const FilterButton = ({ active, onClick }: { active: number; onClick: () => void }) => (
  <Button variant="outline" size="icon" className="relative size-11" title="Filters" aria-label={active ? `Filters, ${activeFiltersLabel(active)}` : 'Filters'} onClick={onClick}>
    <FontAwesomeIcon icon={faFilter} />
    {active ? <Badge aria-hidden className="absolute -top-2 -right-2 h-5 min-w-5 px-1 font-semibold tabular-nums">{active}</Badge> : null}
  </Button>
)
