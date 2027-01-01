import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from '@tanstack/react-router'
import type { appPaths } from '../router/appLinks'

type FilteredPage = typeof appPaths.discoverMovies | typeof appPaths.discoverTvShows | typeof appPaths.discoverMusic

/**
 * Whether a Discover page's filters are open. A link such as a genre's Sort
 * and filter opens the page with the dialog already open. It is mounted the
 * first time it is opened, and anew each time `opened` changes, so it starts
 * from what the page shows.
 */
export const useFiltersDialog = (path: FilteredPage) => {
  const navigate = useNavigate()
  const arriving = useLocation({ select: (location) => location.state.filtering === true })
  const [filtering, setFiltering] = useState(arriving)
  const [opened, setOpened] = useState(arriving ? 1 : 0)
  // Only on arriving: Back and a reload show the page without it.
  useEffect(() => {
    if (arriving) void navigate({ to: path, search: true, replace: true, resetScroll: false })
  }, [arriving, navigate, path])
  return { filtering, setFiltering, opened, openFilters: () => { setOpened(opened + 1); setFiltering(true) } }
}
