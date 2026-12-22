import { Navigate } from '@tanstack/react-router'
import { useAuth } from '../contexts/AuthContext'
import { useArrServers } from '../hooks/useArrServers'
import { arrAppSlug } from '../lib/arrServers'
import { HOME_PATH } from '../router/routePaths'

/** The old Downloads address: opens the first Arr app by name, or Home when there is none. */
export const DownloadsRedirect = () => {
  const { isAdministrator } = useAuth()
  const { servers, loading } = useArrServers(isAdministrator)
  if (isAdministrator && loading) return null
  const first = [...servers].sort((a, b) => a.name.localeCompare(b.name))[0]
  if (!isAdministrator || !first) return <Navigate to={HOME_PATH} replace />
  return <Navigate to="/admin/arr-apps/$appId" params={{ appId: arrAppSlug(servers, first) }} replace />
}

export default DownloadsRedirect
