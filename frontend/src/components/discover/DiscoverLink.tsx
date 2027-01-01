import { Link, useLocation, type LinkComponentProps } from '@tanstack/react-router'
import { searchPlace } from '../../lib/discover'

/** Movies or TV Shows when this visit started there, for the search box above a title's page; otherwise nothing, for all of Discover. */
export const useSearchPlace = () => useLocation({ select: ({ pathname, state }) => searchPlace(pathname, state.searchIn) })

/** A link between Discover's pages that remembers whether the visit started on Movies or TV Shows. */
export const DiscoverLink = (props: LinkComponentProps) => {
  const searchIn = useSearchPlace()
  return <Link {...props} state={searchIn ? { searchIn } : undefined} />
}
