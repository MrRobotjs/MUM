import { useEffect, useRef, useSyncExternalStore } from 'react'
import useSWR from 'swr'
import { useAuth } from '../contexts/AuthContext'
import { watchActivity } from '../lib/activityRealtime'
import { fetchHome, fetchWatching, HOME_API_PATH, WATCHING_PATH } from '../lib/home'
import { getRealtimeState, onConnectionChange } from '../lib/realtimeSocket'
import { getAuthSnapshot, subscribeToAuthStore } from '../store/authStore'
import { usePlaybackClock } from './usePlaybackClock'

const subscribeConnection = (changed: () => void) => onConnectionChange(() => changed())
const readConnection = () => getRealtimeState().connected

/** The signed-in person's Home page and streams, kept under who they are and their sign-in, so nobody else is ever shown them. */
export function useHome() {
  const { user } = useAuth()
  const { accessToken: token } = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot)
  const connected = useSyncExternalStore(subscribeConnection, readConnection, () => false)
  const actor = token ? user?.uuid : undefined
  const home = useSWR(actor ? [HOME_API_PATH, actor, token] : null, fetchHome, { refreshInterval: 60000 })
  const watching = useSWR(actor ? [WATCHING_PATH, actor, token] : null, fetchWatching, { refreshInterval: connected ? 0 : 5000, shouldRetryOnError: false })
  const { mutate: refreshHome } = home, { mutate: refreshWatching } = watching
  // The live update only says that something changed; what changed is read with the person's own sign-in.
  useEffect(() => {
    if (actor) return watchActivity(actor, 'own', () => { void refreshWatching().catch(() => {}) })
  }, [actor, token, refreshWatching])
  const live = usePlaybackClock(watching.error ? undefined : watching.data?.live)
  // A stream that ended belongs under Recently watched.
  const playing = watching.data?.live.sessions.map((s) => s.session_key).join()
  const before = useRef(playing)
  useEffect(() => {
    if (before.current && playing !== undefined && playing !== before.current) void refreshHome().catch(() => {})
    before.current = playing
  }, [playing, refreshHome])
  return { home: home.data, error: home.error as Error | undefined, loading: home.isLoading, retry: () => void refreshHome(), streams: live?.sessions ?? [], colors: watching.data?.colors ?? {} }
}
