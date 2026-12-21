import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBell, faCheck } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import type { DiscoverTitle } from '../../lib/discover'
import { canFollow, followRequest, unfollowRequest } from '../../lib/requests'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/**
 * Follow request / Following: on someone else's open request, people who could
 * request the title follow it to get its notices. Following never makes a
 * request; Following stops it.
 */
export const FollowRequestButton = ({ title, allowed, fourK = false }: { title: DiscoverTitle; allowed: boolean; fourK?: boolean }) => {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [busy, setBusy] = useState(false)
  const state = fourK ? title.request_4k : title.request
  const following = Boolean(state?.following)
  if (!following && !canFollow(state, allowed)) return null
  const input = { media_type: title.media_type, tmdb_id: title.tmdb_id, is_4k: fourK }
  const name = fourK ? `${title.title} in 4K` : title.title
  const toggle = async () => {
    setBusy(true)
    try {
      if (following) {
        await unfollowRequest(input)
        success(`You stopped following the request for ${name}.`)
      } else {
        await followRequest(input)
        success(`You’re following the request for ${name}. You’ll be told when it’s approved, declined or available.`)
      }
      await refresh()
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  const label = following ? 'Following' : fourK ? 'Follow 4K request' : 'Follow request'
  return (
    <Button variant="outline" onClick={() => void toggle()} disabled={busy} title={following ? 'Stop following this request' : 'Get this request’s notices'}>
      {busy ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={following ? faCheck : faBell} />}{label}
    </Button>
  )
}
