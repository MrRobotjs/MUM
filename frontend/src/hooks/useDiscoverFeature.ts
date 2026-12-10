import { useAuth } from '../contexts/AuthContext'
import { discoverFeatureFrom, type DiscoverFeature } from '../lib/discoverSettings'

/** Whether Discover is on and which media types can be requested. */
export function useDiscoverFeature(): DiscoverFeature & { allows: (kind: 'movie' | 'tv') => boolean } {
  const { session } = useAuth()
  const feature = discoverFeatureFrom(session?.feature_flags)
  return { ...feature, allows: (kind) => (kind === 'movie' ? feature.movies : feature.tv) }
}
