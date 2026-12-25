import { issueWhere, type Issue } from '../lib/issues'
import { useDiscoverAlbum } from './useDiscover'

/** Which part of its title an issue is about. An album's track comes with its name, "Track 3, Strangers", once the album is read; the number alone does until then. */
export const useIssueWhere = (issue: Pick<Issue, 'media_type' | 'album_id' | 'season' | 'episode' | 'disc' | 'track'>) => {
  const { album } = useDiscoverAlbum(issue.media_type === 'album' && issue.track ? issue.album_id : null)
  const where = issueWhere(issue)
  const name = where && issue.track ? album?.tracks.find((t) => t.disc === issue.disc && t.position === issue.track)?.title : undefined
  return name ? `${where}, ${name}` : where
}
