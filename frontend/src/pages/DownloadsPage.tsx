import { Navigate } from '@tanstack/react-router'
import { PageHeader } from '../components'
import { InfoButton } from '../components/common/InfoButton'
import { StuckDownloadsList } from '../components/discover/StuckDownloadsList'
import { useAuth } from '../contexts/AuthContext'
import { HOME_PATH } from '../router/routePaths'

/** Downloads: what Radarr and Sonarr are stuck on and what was removed lately. Administrators only. */
export const DownloadsPage = () => {
  const { isAdministrator } = useAuth()
  if (!isAdministrator) return <Navigate to={HOME_PATH} replace />
  return (
    <div className="space-y-6">
      <PageHeader
        title="Downloads"
        description="Downloads Radarr and Sonarr are stuck on, and what was removed lately."
        info={
          <InfoButton title="Reading the posters" label="About the bars under the posters">
            <p>Every check looks at each download in the queue. The bar under a poster counts the checks in a row that download made no progress.</p>
            <p>When the bar is full, the download is removed and, if the server is set to search again, a new copy is looked for. A server in a dry run only lists it.</p>
            <p><strong>Import failed</strong> downloads finished but couldn't be imported. They fill a bar only on servers set to remove failed imports; elsewhere they show <strong>Listed only</strong>.</p>
          </InfoButton>
        }
      />
      <StuckDownloadsList />
    </div>
  )
}

export default DownloadsPage
